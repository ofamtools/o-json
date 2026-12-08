package catalog

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"testing/fstest"

	"ofam.dev/o-json/subsystems/values"
	"ofam.dev/ochazuke/core"
)

func TestCatalogEditableProperties(t *testing.T) {
	ctx := context.Background()
	dir := t.TempDir()
	user := filepath.Join(dir, "settings.json")
	if err := os.WriteFile(user, []byte(`{"trail.placement":"title"}`), 0600); err != nil {
		t.Fatal(err)
	}
	source := ConfigSource{ConfigDir: dir, Packaged: fstest.MapFS{
		"config/settings.json": {Data: []byte(`[
			{"kind":"setting","id":"trail.placement","type":"enum","value":"header","options":["header","title","off"],"extra":true},
			{"kind":"setting","id":"row","value":"old","createdAt":"then","starStatus":"unstarred","target":{"kind":"page","id":"main"}}
		]`)},
	}}
	registry := New(Dependencies{})
	loaded, err := registry.Load(ctx, source)
	if err != nil {
		t.Fatal(err)
	}
	key := values.Ref{Kind: "setting", ID: "trail.placement"}
	row, _ := loaded.ByKey(key)
	value, _ := row.Property("value")
	if value != "title" || row.PropertySource("value") != user || row.PropertySource("extra") != "config/settings.json" {
		t.Fatalf("effective record/provenance = %v / %s", row.Properties(), row.PropertySource("value"))
	}
	if _, err := registry.Apply(ctx, DefinitionChange{Target: key, Properties: map[string]any{"value": "invalid"}}); err == nil {
		t.Fatal("accepted invalid enum")
	}
	if _, err := os.Stat(filepath.Join(dir, editsFile)); !os.IsNotExist(err) {
		t.Fatalf("invalid edit wrote to disk: %v", err)
	}
	if _, err := registry.Apply(ctx, DefinitionChange{Target: key, Properties: map[string]any{"value": "off"}}); err != nil {
		t.Fatal(err)
	}
	if got, _ := row.Property("value"); got != "title" {
		t.Fatalf("published edit changed old generation to %v", got)
	}

	renamed := values.Ref{Kind: "note", ID: "renamed"}
	oldKey := values.Ref{Kind: "setting", ID: "row"}
	change := DefinitionChange{Target: oldKey, Properties: map[string]any{
		"id": renamed.ID, "kind": renamed.Kind, "createdAt": "now",
		"starStatus": "starred", "target": map[string]any{"kind": "page", "id": "other"},
	}}
	if _, err := registry.Apply(ctx, change); err != nil {
		t.Fatal(err)
	}
	reloaded, err := New(Dependencies{}).Load(ctx, source)
	if err != nil {
		t.Fatal(err)
	}
	if _, ok := reloaded.ByKey(oldKey); ok {
		t.Fatal("old identity reappeared after reopening registry")
	}
	record, ok := reloaded.ByKey(renamed)
	if star, _ := record.Property("starStatus"); !ok || star != "starred" {
		t.Fatalf("persisted identity or status missing: %v", record.Properties())
	}
	if row, _ := reloaded.ByKey(key); row.stringProperty("value") != "off" {
		t.Fatalf("persisted trail preference = %v", row.Properties())
	}
}

func TestCatalogOverlayModeIsolation(t *testing.T) {
	ctx := context.Background()
	registry := New(Dependencies{})
	layers := []DefinitionLayer{{Source: "packaged", Priority: 10, Data: []byte(`[
		{"kind":"mode","id":"normal"},
		{"kind":"mode","id":"overlay","overlay":true},
		{"kind":"page","id":"edit","mode":"overlay","placement":"overlay"},
		{"kind":"binding","id":"normal:x","mode":"normal","keys":["x"],"command":"page.next"}
	]`)}}
	if _, err := registry.Load(ctx, ConfigSource{Contributions: layers}); err != nil {
		t.Fatal(err)
	}
	over := values.Ref{Kind: "mode", ID: "overlay"}
	bad := DefinitionChange{Target: over, Properties: map[string]any{"base": "normal"}}
	if _, err := registry.Apply(ctx, bad); err == nil || !strings.Contains(err.Error(), "inherits normal") {
		t.Fatalf("overlay edit error = %v", err)
	}
	row, _ := registry.Resolve(over)
	if value, ok := row.Property("base"); ok {
		t.Fatalf("invalid mode published with base %v", value)
	}
}

func TestCatalogCompositionAndLayers(t *testing.T) {
	ctx := context.Background()
	registry := New(Dependencies{})
	source := ConfigSource{Contributions: []DefinitionLayer{
		{Source: "packaged", Priority: 10, Data: []byte(`[
			{"kind":"verb","id":"open-page","steps":[{"command":"page.open","args":{"id":"$args.id"}}]},
			{"kind":"theme","id":"example","name":"base","extra":true}
		]`)},
		{Source: "plugin-a", Priority: 20, Data: []byte(`{"kind":"theme","id":"example","name":"earlier"}`)},
		{Source: "plugin-b", Priority: 20, Data: []byte(`{"kind":"theme","id":"example","name":"later"}`)},
	}}
	definitions, err := registry.Load(ctx, source)
	if err != nil {
		t.Fatal(err)
	}
	row, _ := definitions.ByKey(values.Ref{Kind: "theme", ID: "example"})
	if extra, _ := row.Property("extra"); row.stringProperty("name") != "later" || extra != true {
		t.Fatalf("overlay precedence = %v", row.Properties())
	}
	steps, err := definitions.Commands(core.Command{ID: "open-page", Args: map[string]any{"id": "main"}})
	if err != nil || len(steps) != 1 || steps[0].ID != core.CmdPageOpen || steps[0].Arg("id") != "main" {
		t.Fatalf("compiled commands = %v, error = %v", steps, err)
	}
	source.Contributions = append(source.Contributions, DefinitionLayer{Source: "cycle", Priority: 30, Data: []byte(`[
		{"kind":"verb","id":"a","steps":[{"command":"b"}]},
		{"kind":"verb","id":"b","steps":[{"command":"a"}]}
	]`)})
	if _, err := registry.Load(ctx, source); err == nil || !strings.Contains(err.Error(), "cyclic reference") {
		t.Fatalf("expected source-qualified cycle error, got %v", err)
	}
	if _, ok := registry.Resolve(row.Key()); !ok {
		t.Fatal("failed load discarded the published generation")
	}
}
