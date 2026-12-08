package main

import (
	"context"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"testing"

	"ofam.dev/o-json/subsystems/presentation"
	"ofam.dev/ochazuke/core"
	"ofam.dev/ochazuke/ui"
	"ofam.dev/oden"
)

func TestAppCatalogBracketBindings(t *testing.T) {
	app := loadAppCatalog("")
	for _, binding := range app.Bindings() {
		for _, key := range binding.Keys {
			want := map[string]string{"[": core.CmdPagePrev, "]": core.CmdPageNext}[key]
			if want != "" && (len(binding.Keys) != 1 || binding.Command != want) {
				t.Fatalf("bracket %q bound to %q in %v", key, binding.Command, binding.Keys)
			}
		}
	}
	keymap, err := core.NewKeymap(app.Modes(), app.Bindings(), app.Specs()...)
	if err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct{ mode, key, want string }{
		{"normal", "[", core.CmdPagePrev}, {"normal", "]", core.CmdPageNext},
		{"settings", "[", core.CmdPagePrev}, {"settings", "]", core.CmdPageNext},
	} {
		result := keymap.Resolve(core.KeyQuery{Mode: tc.mode, Chain: []core.ContextFrame{{Scope: "app"}}, Key: tc.key})
		if result.Command == nil || result.Command.ID != tc.want {
			t.Errorf("mode %s, key %s resolved to %v, want %s", tc.mode, tc.key, result.Command, tc.want)
		}
	}
}

func TestAppCatalogEffectiveCLI(t *testing.T) {
	dir := t.TempDir()
	writeConfigTestFile(t, dir, "settings.json", `{"trail.placement":"title"}`)
	writeConfigTestFile(t, dir, "bindings.json", `{"bindings":[{"mode":"normal","keys":["Z"],"command":"history.undo"}]}`)
	app := loadAppCatalog(dir)
	if notes := app.Notes(); len(notes) != 0 {
		t.Fatal(notes)
	}
	if got := app.Settings().String("trail.placement", ""); got != "title" {
		t.Fatalf("trail placement = %q", got)
	}
	if top := app.Bindings()[0]; !slices.Equal(top.Keys, []string{"Z"}) || top.Command != "history.undo" {
		t.Fatalf("effective override = %+v", top)
	}
	invoked := []string{}
	commands := app.cliCommands(map[string]oden.Command{
		"cli.query": {Run: func(_ context.Context, argv []string) error {
			invoked = slices.Clone(argv)
			return nil
		}},
	})
	argv := []string{"-", "--", "-.a"}
	command := commands[slices.IndexFunc(commands, func(command oden.Command) bool { return command.Name == "query" })]
	if err := command.Run(context.Background(), argv); err != nil || !reflect.DeepEqual(invoked, argv) {
		t.Fatalf("argv = %q, error = %v", invoked, err)
	}
}

func TestAppCatalogUniversalPropertyPresenter(t *testing.T) {
	dir := t.TempDir()
	writeConfigTestFile(t, dir, "definitions.json", `[
		{"kind":"setting","id":"sample","value":true,"type":"bool","title":"Sample","extra":42,
		 "createdAt":"old","updatedAt":"new","starStatus":"unstarred","pinStatus":"unpinned",
		 "markStatus":"unmarked","archiveStatus":"active","snoozedUntil":null,
		 "parent":{"kind":"page","id":"main"}}
	]`)
	app := loadAppCatalog(dir)
	inputs := app.PropertyValues(core.Ref{Kind: "setting", ID: "sample"})
	want := []string{"archiveStatus", "createdAt", "extra", "id", "kind", "markStatus", "parent", "pinStatus", "snoozedUntil", "starStatus", "title", "type", "updatedAt", "value"}
	var got []string
	for _, input := range inputs {
		presenter := presentation.NewPropertyPresenter(input)
		node := presenter.Project()
		edit := presenter.Edit()
		got = append(got, edit.Arg("property"))
		if node.Ref == nil || *node.Ref != *edit.Target || node.Scope != "property" || len(node.Actions) == 0 {
			t.Errorf("property %s does not expose its edit: %+v", input.ID, node)
		}
		if edit.Arg("property") == "value" {
			if err := app.Apply(context.Background(), edit); err != nil {
				t.Fatal(err)
			}
		}
	}
	if !slices.Equal(got, want) {
		t.Fatalf("presented properties = %v, want %v", got, want)
	}
	if app.Settings().Bool("sample", true) {
		t.Fatal("setting did not apply the same edit command as record properties")
	}
	settings, ok := app.Page("__settings")
	if !ok || settings.Kind != ui.KindVStack {
		t.Fatalf("settings page = %+v", settings)
	}
}

func writeConfigTestFile(t *testing.T, dir, name, body string) {
	t.Helper()
	if err := os.WriteFile(filepath.Join(dir, name), []byte(body), 0600); err != nil {
		t.Fatal(err)
	}
}
