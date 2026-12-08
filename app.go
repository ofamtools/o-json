package main

import (
	"context"
	"fmt"
	"maps"
	"os"
	"slices"
	"strings"

	"ofam.dev/o-json/subsystems/structure"
	"ofam.dev/o-json/subsystems/values"
	"ofam.dev/o-json/subsystems/workspace"
	"ofam.dev/ochazuke/config"
	"ofam.dev/ochazuke/core"
	otea "ofam.dev/ochazuke/tea"
	"ofam.dev/ochazuke/ui"
	"ofam.dev/ochazuke/widgets/bindings"
	"ofam.dev/ochazuke/widgets/input"
	"ofam.dev/ochazuke/widgets/pathpicker"
	"ofam.dev/ochazuke/widgets/picker"
)

// window is one data pane: which buffer it shows, its view and the view's
// own position. Scroll offsets are derived while drawing.
type window struct {
	buf, view            int
	kv, sub              bool   // pretty: key: value lines; raw: focused subtree only
	format               string // raw: "", "pretty" or "minified"
	open                 map[string]bool
	anchor               int // nested visual selection anchor row, -1 when off
	line, off            int // pretty cursor line and scroll
	seen                 string
	colOff, tOff         int
	rel                  Relation
	relPaths             []Path
	relKey               string
	ed                   *input.Model
	edRaw                string // the buffer text the editor last matched
	edBuf                int
	edPath               string
	edAt, edLen          int // byte range of the edited subtree in the buffer text
	rawFolds             map[int]bool
	readerIdx, readerOff int
	md                   *mdState // view 6's reader (markdown_view.go)
}

func newWindow(buf, view int) *window {
	return &window{buf: buf, view: view, anchor: -1, open: map[string]bool{}, edBuf: -1, rawFolds: map[int]bool{}}
}

func (w *window) nestedOpen(p string, d int) bool {
	if v, ok := w.open[p]; ok {
		return v
	}
	return d == 0
}

// bufUI is the per-buffer interface state: structure tree folds and cursor,
// the field selection, the focused path and derived caches.
type bufUI struct {
	ver                    int
	open                   map[string]bool
	cursor                 int
	sel                    []Path
	focus                  Path
	prevKey, dispKey, dKey string
	preview, disp          any
	previewRevision        values.Revision
	previewChange          *values.Change
	displayChanges         [2]*values.Change
	tree                   *Schema
	doc                    *textDoc
	index                  structure.ShapeIndex
}

func (u *bufUI) schemaOpen(s *Schema, d int) bool {
	if v, ok := u.open[s.Path.String()]; ok {
		return v
	}
	return d < 2
}

type prompt struct {
	kind, label string // filter, field, rename, entries, wrap-object, nest, jq, saveas
	ed          *input.Model
	root        Path
	field       string
	fields      []string
}

type pickModal struct {
	kind   string // palette, buffers, grain, format, convert, nest, jqbuilder
	action core.Command
	m      *picker.Model
	paths  []Path
	op     Operation
	target Path
	field  string
	fields []string
}

// App is the whole session. Handlers run one at a time on the engine loop
// and change it in place; the view reads it.
type App struct {
	workspace        *workspace.Workspace
	pendingSelection *paneSelection
	sessionID        values.Ref
	catalog          *appCatalog
	copyEnabled      bool
	ring             *BufferRing
	uis              map[int]*bufUI
	wins             []*window
	win              int        // active data window
	focusID          string     // focused pane node (nodeTree, winNode(i), ...): the page frame's FocusID outside the prompt
	docs             *docsState // the Documents pane (documents_view.go)
	nestedUI         nestedUI   // nested.badges, nested.inline (markdown_view.go)
	prompt           *prompt
	jq               struct {
		val                any
		err, expr          string
		ok, ready, running bool // ok: val is a result; ready: it is the current query's
		seq                int
		gen                uint64
		token              values.RunToken
	}
	saveFormat  string // W: the format picked for the next save, "" follows the extension
	match       string
	inner       bool
	follow      bool // the tree cursor follows the focus after the next step
	filesFor    string
	w, h        int
	status      string
	tone        string
	confirm     string
	prevConfirm string

	km             *core.Keymap
	commandScopes  map[string]string
	bindings       []core.Binding
	specs          []core.CommandSpec
	theme          ui.Theme
	help           *bindings.Model
	helpHints      bool // help.hints: the help window's footer lists its keys
	fs             pathpicker.FS
	cwd            string
	cfgDir         string
	reader         *Reader
	readerState    ReaderState
	notes          []string
	trailPlacement string
}

func (a *App) note(m string) { a.status, a.tone = m, "success" }
func (a *App) info(m string) { a.status, a.tone = m, "info" }
func (a *App) warn(m string) { a.status, a.tone = m, "warning" }
func (a *App) fail(m string) { a.status, a.tone = m, "error" }

func (a *App) cur() *Buffer    { return a.ring.Current() }
func (a *App) active() *window { return a.wins[a.win] }
func (a *App) touch(b *Buffer) { a.bufUI(b).ver++ }
func (a *App) curUI() *bufUI   { return a.bufUI(a.cur()) }

func (a *App) buf(id int) *Buffer {
	for _, b := range a.ring.List() {
		if b.ID == id {
			return b
		}
	}
	return a.cur()
}

func (a *App) bufUI(b *Buffer) *bufUI {
	u := a.uis[b.ID]
	if u == nil {
		u = &bufUI{open: map[string]bool{}, focus: Path{}}
		a.uis[b.ID] = u
	}
	return u
}

type srow struct {
	s     *Schema
	depth int
	open  bool
}

func (a *App) structRows(b *Buffer) []srow {
	u := a.bufUI(b)
	var out []srow
	var walk func(s *Schema, d int)
	walk = func(s *Schema, d int) {
		open := len(s.Children) > 0 && u.schemaOpen(s, d)
		out = append(out, srow{s, d, open})
		if open {
			for _, c := range s.Children {
				walk(c, d+1)
			}
		}
	}
	if root := a.schema(b); root != nil {
		walk(root, 0)
	}
	return out
}

// sync runs after every handler: it keeps the focus on an existing value,
// lets the structure tree follow a focus moved in a data view, and sets the
// page's focus and mode from the pane, view and prompt.
func (a *App) sync(s core.State) core.State {
	a.settleFocus()
	for _, w := range a.wins {
		a.display(a.buf(w.buf))
	}
	v := a.display(a.cur())
	if a.queryProjection(a.cur()) {
		u := a.curUI()
		if _, ok := AtPath(v, u.focus); !ok {
			u.focus = resolvePath(v, u.focus)
		}
	}
	f := s.Pages[pageID]
	f.FocusID, f.Mode = a.focusID, "normal"
	if a.prompt != nil {
		f.FocusID, f.Mode = nodePrompt, "prompt"
	} else if a.focusScope() == viewScopes[viewRaw] {
		f.Mode = "vim"
	}
	focus := f.FocusID
	if s.ActivePage != pageID || len(s.Modals) > 0 {
		focus = s.ActiveFrame().FocusID
	}
	a.reconcileWorkspace(focus)
	a.follow = false
	for _, w := range a.wins {
		if w.view == viewRaw {
			a.ensureEditor(w, a.buf(w.buf))
		}
	}
	a.preparePresentation()
	s.Pages = maps.Clone(s.Pages)
	s.Pages[pageID] = f
	return s
}

func (a *App) openTo(u *bufUI, s *Schema, target Path) {
	for _, c := range s.Children {
		if len(c.Path) < len(target) && pathHasPrefix(target, c.Path) {
			u.open[c.Path.String()] = true
			a.openTo(u, c, target)
		}
	}
}

// newShell opens b with the configuration in configPath (a directory holding
// bindings.json, themes.json and settings.json; "" uses the defaults).
func newShell(b *Buffer, configPath string) *otea.Shell {
	return newShellWithReader(b, configPath, "")
}

// newShellWithReader opens b with configPath and an optional declarative reader.
func newShellWithReader(b *Buffer, configPath, readerName string) *otea.Shell {
	cfg := loadConfig(configPath)
	cfg.Cwd, _ = os.Getwd()
	cfg.ConfigDir = configPath
	cfg.Reader = readerName
	a := newApp(cfg, b)
	a.copyEnabled = cfg.Settings.Bool("clipboard", true) && clipboardAvailable(a.workspace, workspace.ClipboardCanCopy)
	return a.shell()
}

func newApp(cfg Config, b *Buffer) *App {
	a := &App{ring: &BufferRing{}, uis: map[int]*bufUI{}, fs: cfg.FS, cwd: cfg.Cwd, cfgDir: cfg.ConfigDir, notes: cfg.Notes, theme: ui.DefaultDarkTheme(), focusID: nodeTree}
	deps := workspace.Dependencies{}
	if cfg.Copy != nil {
		deps.Copy = func(_ context.Context, text string) error { return cfg.Copy(text) }
	}
	a.workspace, a.copyEnabled = workspace.New(deps), cfg.Copy != nil
	a.sessionID = newSessionRef()
	if a.fs == nil {
		a.fs = pathpicker.OSFS{}
	}
	a.catalog = cfg.catalog
	if a.catalog == nil {
		a.catalog = loadAppCatalog("")
	}
	set := a.catalog.Settings()
	if cfg.Settings != nil {
		set = cfg.Settings
	}
	modes, bindings, specs := a.catalog.Modes(), a.catalog.Bindings(), a.catalog.Specs()
	for _, d := range config.CheckBindings(modes, cfg.Bindings, specs...) {
		if d.Severity == config.SevError {
			a.notes = append(a.notes, fmt.Sprintf("bindings.json #%d: %s", d.Index, d.Message))
		}
	}
	bindings = config.MergeBindings(bindings, cfg.Bindings)
	a.commandScopes = a.catalog.Scopes()
	a.theme = a.catalog.Theme()
	if cfg.Theme != nil {
		a.theme = *cfg.Theme
	}
	a.docs = newDocsState(set)
	a.notes = append(a.notes, a.docs.notes...)
	a.loadInteractionConfig(set, modes, bindings, specs)
	a.adoptDocs(b)
	a.ring.Add(b)
	a.wins = []*window{newWindow(b.ID, viewNested)}
	if _, arr := b.Value.([]any); arr {
		a.active().view = viewTable
	}
	a.openFocus()
	if cfg.Reader != "" {
		a.activateReader(cfg.Reader)
	}
	if b.Editable && b.Path == "" && strings.TrimSpace(b.RawText) == "" {
		a.startScratch(b)
	}
	if len(a.notes) > 0 {
		a.warn(strings.Join(a.notes, " · "))
	}
	return a
}

func (a *App) loadInteractionConfig(set *config.Settings, modes []core.Mode, keys []core.Binding, specs []core.CommandSpec) {
	a.trailPlacement = set.String("trail.placement", "header")
	a.match = set.String("matchMode", "substring")
	if !slices.Contains(matchModes, a.match) {
		a.match = "substring"
		a.notes = append(a.notes, "settings: matchMode must be substring, fuzzy or regex")
	}
	a.inner = set.Bool("innerJoin", false)
	a.helpHints = set.Bool("help.hints", true)
	a.nestedUI = readNestedUI(set)
	a.bindings, a.specs = keys, specs
	km, err := core.NewKeymap(modes, keys, specs...)
	if err != nil {
		a.notes = append(a.notes, "bindings: "+strings.ReplaceAll(err.Error(), "\n", "; "))
	}
	if km != nil {
		km.Settings = set.Merged
	}
	a.km, a.help = km, bindings.New(modes, keys, specs...)
}

func (a *App) quit(s core.State, c core.Command) (core.State, []core.Effect) {
	for _, b := range a.ring.List() {
		if b.Dirty && a.prevConfirm != "quit" {
			a.confirm = "quit"
			a.warn(bufName(b) + " has unsaved edits · press q again to quit without saving (ctrl+s saves)")
			return s, nil
		}
	}
	return s, []core.Effect{core.QuitEffect{}}
}
