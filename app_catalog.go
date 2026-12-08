package main

import (
	"context"
	"embed"
	"encoding/json"
	"fmt"
	"slices"
	"strings"
	"sync"

	"ofam.dev/o-json/subsystems/catalog"
	"ofam.dev/o-json/subsystems/values"
	"ofam.dev/ochazuke/config"
	"ofam.dev/ochazuke/core"
	"ofam.dev/ochazuke/ui"
	"ofam.dev/ochazuke/widgets/pathpicker"
)

//go:embed config/*.json readers/*.json
var appConfigFiles embed.FS

// Config supplies a registry generation and the process adapters an App uses.
type Config struct {
	Bindings  []core.Binding
	Theme     *ui.Theme
	Settings  *config.Settings
	Copy      func(string) error
	FS        pathpicker.FS
	Cwd       string
	ConfigDir string
	Reader    string
	Notes     []string
	catalog   *appCatalog
}

type appCatalog struct {
	mu          sync.RWMutex
	registry    *catalog.Catalog
	definitions catalog.Definitions
	notes       []string
}

var packagedCatalog = loadAppCatalog("")
var defaultSettings = packagedCatalog.Settings().Merged()
var modes = packagedCatalog.Modes()

func defaultBindings() []core.Binding  { return packagedCatalog.Bindings() }
func commandSpecs() []core.CommandSpec { return packagedCatalog.Specs() }
func cmdScopes() map[string]string     { return packagedCatalog.Scopes() }

func loadConfig(dir string) Config {
	app := loadAppCatalog(dir)
	theme := app.Theme()
	return Config{Settings: app.Settings(), Theme: &theme, Notes: app.Notes(), catalog: app, ConfigDir: dir}
}

func loadAppCatalog(dir string) *appCatalog {
	ctx := context.Background()
	source := catalog.ConfigSource{Packaged: appConfigFiles, Contributions: frameworkLayers()}
	registry := catalog.New(catalog.Dependencies{Atoms: appAtoms()})
	app := &appCatalog{registry: registry}
	defaults, err := registry.Load(ctx, source)
	if err != nil {
		panic(fmt.Errorf("packaged o-json configuration: %w", err))
	}
	app.definitions = defaults
	if dir == "" {
		return app
	}
	source.ConfigDir, source.ReaderDirs = dir, userReaderDirs(dir)
	if effective, err := registry.Load(ctx, source); err != nil {
		app.notes = append(app.notes, err.Error())
	} else {
		app.definitions = effective
	}
	return app
}

func (a *appCatalog) Definitions() catalog.Definitions {
	a.mu.RLock()
	defer a.mu.RUnlock()
	return a.definitions
}

func (a *appCatalog) Notes() []string { return slices.Clone(a.notes) }

func (a *appCatalog) Apply(ctx context.Context, c core.Command) error {
	if c.Target == nil {
		return fmt.Errorf("property edit needs a target")
	}
	property := c.Arg("property")
	value, exists := c.Args["value"]
	if property == "" || !exists {
		return fmt.Errorf("property edit needs a property and value")
	}
	change := catalog.DefinitionChange{
		Target:     values.Ref{Kind: c.Target.Kind, ID: c.Target.ID},
		Properties: map[string]any{property: value},
	}
	a.mu.Lock()
	defer a.mu.Unlock()
	next, err := a.registry.Apply(ctx, change)
	if err == nil {
		a.definitions = next
	}
	return err
}

func (a *appCatalog) Bindings() []core.Binding {
	return decodeDefinitions[core.Binding](a.Definitions(), "binding")
}

func (a *appCatalog) Modes() []core.Mode {
	var out []core.Mode
	for _, definition := range a.Definitions().ByKind("mode") {
		var mode core.Mode
		if definition.Decode(&mode) == nil {
			mode.Name = definition.Key().ID
			out = append(out, mode)
		}
	}
	return out
}

func (a *appCatalog) Specs() []core.CommandSpec {
	return decodeDefinitions[core.CommandSpec](a.Definitions(), "verb")
}

func (a *appCatalog) Scopes() map[string]string {
	out := map[string]string{}
	for _, verb := range a.Definitions().ByKind("verb") {
		value, _ := verb.Property("scope")
		if scope, ok := value.(string); ok {
			out[verb.Key().ID] = scope
		}
	}
	return out
}

func (a *appCatalog) Settings() *config.Settings {
	return settingsFrom(a.Definitions())
}

func settingsFrom(definitions catalog.Definitions) *config.Settings {
	defaults := map[string]any{}
	for _, record := range definitions.ByKind("setting") {
		defaults[record.Key().ID], _ = record.Property("value")
	}
	settings, _ := config.LoadSettings(nil, defaults)
	return settings
}

func decodeDefinitions[T any](definitions catalog.Definitions, kind string) []T {
	rows := definitions.ByKind(kind)
	out := make([]T, 0, len(rows))
	for _, row := range rows {
		var typed T
		if row.Decode(&typed) == nil {
			out = append(out, typed)
		}
	}
	return out
}

func (a *appCatalog) Page(id string) (ui.ViewNode, bool) {
	page, ok := a.pageDefinition(id)
	return page.View, ok
}

func (a *appCatalog) Theme() ui.Theme {
	definitions := a.Definitions()
	settings := settingsFrom(definitions)
	preset := selectTheme(definitions, settings.String("theme", ""))
	theme := ui.DefaultDarkTheme()
	if preset.Key().ID != "" {
		theme = overlayTheme(theme, preset)
	}
	if custom, ok := definitions.ByKey(values.Ref{Kind: "theme", ID: "custom"}); ok {
		theme = overlayTheme(theme, custom)
	}
	if density := settings.String("density", ""); density != "" {
		theme.Density = density
	}
	if borders := settings.String("borders", ""); borders != "" {
		theme.BorderStyle = borders
	}
	return theme
}

func (a *appCatalog) Themes() []ui.Theme {
	var themes []ui.Theme
	for _, record := range a.Definitions().ByKind("theme") {
		if preset, _ := record.Property("preset"); preset != nil {
			themes = append(themes, overlayTheme(ui.DefaultDarkTheme(), record))
		}
	}
	return themes
}

func selectTheme(definitions catalog.Definitions, name string) catalog.Definition {
	var fallback catalog.Definition
	for _, record := range definitions.ByKind("theme") {
		var descriptor struct {
			Aliases []string `json:"aliases"`
			Default bool     `json:"default"`
		}
		_ = record.Decode(&descriptor)
		if name == record.Key().ID || slices.Contains(descriptor.Aliases, name) {
			return record
		}
		if descriptor.Default {
			fallback = record
		}
	}
	return fallback
}

func overlayTheme(base ui.Theme, record catalog.Definition) ui.Theme {
	var descriptor struct {
		Preset *ui.Theme `json:"preset"`
	}
	_ = record.Decode(&descriptor)
	if descriptor.Preset != nil {
		base = *descriptor.Preset
	}
	data, _ := json.Marshal(record)
	theme, _ := config.LoadTheme(data, base)
	return theme
}

func frameworkLayers() []catalog.DefinitionLayer {
	type themeRecord struct {
		Kind   string   `json:"kind"`
		ID     string   `json:"id"`
		Preset ui.Theme `json:"preset"`
	}
	var themes []themeRecord
	for _, theme := range ui.ThemePresets() {
		themes = append(themes, themeRecord{Kind: "theme", ID: theme.Name, Preset: theme})
	}
	data, err := json.Marshal(themes)
	if err != nil {
		panic(fmt.Errorf("framework themes: %w", err))
	}
	return []catalog.DefinitionLayer{{Source: "ochazuke/themes", Data: data}}
}

// appAtoms describes executable operations supplied by the app's handlers.
// User-facing descriptions, bindings, scope and composition live in JSON.
func appAtoms() catalog.AtomicCatalog {
	atoms := catalog.AtomicCatalog{}
	for _, id := range strings.Fields(appAtomIDs) {
		atoms[id] = core.CommandSpec{ID: id}
	}
	return atoms
}

const appAtomIDs = `
app.close app.quit buffer.alt buffer.new buffer.next buffer.open-document buffer.paste buffer.pick
buffer.prev buffer.switch cli.capabilities cli.convert cli.documents cli.flatten cli.query
cli.reader cli.run cli.structure cli.timeline cli.tutorial clipboard.done column.drop column.rename
density.cycle document.next document.open document.prev document.show document.yank-source
documents.toggle edit.toggle editor.key file.load file.open file.save file.saveas file.write
files.backspace files.close files.insert filter.all filter.clear filter.field filter.mode
filter.start flatten flatten.inner help.close help.filter.accept help.filter.backspace
help.filter.cancel help.filter.insert help.open history.redo history.undo input.backspace
input.char.left input.char.right input.delete.char input.kill.line.back input.kill.line.forward
input.kill.word.back input.kill.word.forward input.line.end input.line.start input.transpose
input.word.left input.word.right input.yank.kill jq.builder jq.chip jq.open jq.result
markdown.code.yank markdown.heading.jump markdown.link.next markdown.link.open markdown.link.prev
markdown.toc.next markdown.toc.prev markdown.toc.toggle motion.left nested.visual palette.open
pane.enter pane.focus pane.toggle pathpicker.hidden.toggle pathpicker.mode.cycle pathpicker.open
pathpicker.parent pathpicker.select.current pick.backspace pick.close pick.insert picker.confirm
picker.mode.cycle prompt.accept prompt.cancel prompt.key property.edit raw.fold.all raw.fold.close
raw.fold.none raw.fold.open raw.fold.toggle raw.format raw.scope reader.filter.tools reader.select
reader.set reader.toggle.thinking reader.toggle.tools recipe.load recipe.save select.clear
select.project select.toggle settings.open shape.convert shape.entries shape.group shape.hoist
shape.keyby shape.nest shape.transfer sort.cycle theme.cycle value.expand view.markdown view.nested
view.pretty view.raw view.reader view.table viewer.paste window.close window.next window.only
window.split yank.jq yank.path yank.value
`

type pageDefinition struct {
	Title   string         `json:"title"`
	View    ui.ViewNode    `json:"view"`
	Overlay map[string]any `json:"overlay"`
}

func (a *appCatalog) pageDefinition(id string) (pageDefinition, bool) {
	row, ok := a.Definitions().ByKey(values.Ref{Kind: "page", ID: id})
	var page pageDefinition
	if !ok || row.Decode(&page) != nil {
		return pageDefinition{}, false
	}
	return page, true
}

func (a *appCatalog) mountOverlay(id string, children ...ui.ViewNode) ui.ViewNode {
	page, _ := a.pageDefinition(id)
	content := page.View
	content.Children = append(content.Children, children...)
	return ui.ViewNode{
		ID: id + ".overlay", Kind: ui.KindOverlay, Scope: content.Scope,
		Title: page.Title, Props: page.Overlay, Children: []ui.ViewNode{content},
	}
}

func (a *appCatalog) overlayPercent(id, prop string) int {
	page, _ := a.pageDefinition(id)
	if percent, ok := page.Overlay[prop].(float64); ok {
		return int(percent)
	}
	return 100
}
