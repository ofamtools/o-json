package main

import (
	"os/exec"
	"testing"

	tea "charm.land/bubbletea/v2"
	"ofam.dev/o-json/subsystems/values"
	"ofam.dev/ochazuke/core"
	"ofam.dev/ochazuke/layout"
)

const pairingFixture = `{"orders":[{"items":[{"sku":"A"},{"sku":"B"}]},{"items":[{"sku":"C"}]},{"items":[{"sku":"D"},{"sku":"E"}]}]}`

func workspaceDriver(t *testing.T, raw string) (*App, *driver) {
	t.Helper()
	buffer, err := NewBuffer("", raw, true)
	if err != nil {
		t.Fatal(err)
	}
	app := newApp(Config{Cwd: t.TempDir()}, buffer)
	return app, newDriver(app.shell(), 124, 25)
}

func workspaceCommand(d *driver, id string, args map[string]any) {
	d.send(core.CommandEvent{Command: core.Command{ID: id, Args: args}})
}

func workspaceSelect(d *driver, path string) {
	workspaceCommand(d, "motion.left", map[string]any{"path": path})
}

func workspacePairPath(t *testing.T, app *App, schema, data string) {
	t.Helper()
	paired := app.workspace.Snapshot().Pair()
	pattern, schemaOK := paired.Schema()
	anchor, dataOK := paired.Data()
	if !schemaOK || !dataOK || pattern.String() != schema || anchor.Path().String() != data {
		t.Fatalf("paired locations: schema %s (%t), data %s (%t); want %s and %s",
			pattern.String(), schemaOK, anchor.Path().String(), dataOK, schema, data)
	}
}

func clickWorkspaceItem(t *testing.T, d *driver, id string, match func(layout.Item) bool) {
	t.Helper()
	for _, item := range d.sh.State.Layout.Items[id].Items {
		if match(item) {
			d.send(tea.MouseClickMsg{X: item.Rect.X, Y: item.Rect.Y, Button: tea.MouseLeft})
			return
		}
	}
	t.Fatalf("matching item is not visible in %s: %+v", id, d.sh.State.Layout.Items[id])
}

func TestWorkspaceRoutesPairSelectionAndFocus(t *testing.T) {
	a, d := workspaceDriver(t, pairingFixture)
	d.keys("tab")
	workspaceSelect(d, "orders[2].items[1].sku")
	workspacePairPath(t, a, "orders[].items[].sku", "orders[2].items[1].sku")
	d.keys("tab")
	if got := d.sh.State.ActiveFrame().FocusID; got != nodeTree {
		t.Fatalf("tab focuses %q, want Structure", got)
	}
	workspacePairPath(t, a, "orders[].items[].sku", "orders[2].items[1].sku")
	d.send(tea.WindowSizeMsg{Width: 93, Height: 16})
	workspacePairPath(t, a, "orders[].items[].sku", "orders[2].items[1].sku")
	clickWorkspaceItem(t, d, winNode(0), func(item layout.Item) bool {
		path, ok := a.nestedPathAt(a.active(), a.cur(), item.Index)
		return ok && path.String() == "orders[2].items[1]"
	})
	if got := d.sh.State.ActiveFrame().FocusID; got != winNode(0) {
		t.Fatalf("mouse focuses %q, want Data", got)
	}
	workspacePairPath(t, a, "orders[].items[]", "orders[2].items[1]")
	clickWorkspaceItem(t, d, nodeTree, func(item layout.Item) bool {
		rows := a.structRows(a.cur())
		return item.Index < len(rows) && rows[item.Index].s.Path.String() == "orders[].items[].sku"
	})
	workspacePairPath(t, a, "orders[].items[].sku", "orders[2].items[1].sku")
}

func TestWorkspaceRoutesSplitBuffers(t *testing.T) {
	a, d := workspaceDriver(t, `{"first":{"id":1}}`)
	first := a.cur()
	second, err := NewBuffer("", `{"second":{"id":2}}`, true)
	if err != nil {
		t.Fatal(err)
	}
	second.Name = "second document"
	a.ring.Add(second)
	a.ring.Switch(first.ID)
	d.keys("ctrl+w", "v")
	workspaceSelect(d, "second.id")
	if a.workspace.Snapshot().Scope().Source != bufferRef(second) {
		t.Fatal("pair uses the wrong split window's buffer")
	}
	workspacePairPath(t, a, "second.id", "second.id")
	if a.paneMarked(winNode(0)) {
		t.Fatal("unrelated split buffer received a paired marker")
	}
	d.keys("ctrl+w", "w")
	workspaceSelect(d, "first.id")
	workspacePairPath(t, a, "first.id", "first.id")
	d.keys("ctrl+w", "w")
	workspacePairPath(t, a, "second.id", "second.id")
}

func TestWorkspaceRoutesReorderUndo(t *testing.T) {
	a, d := workspaceDriver(t, `[{"id":3},{"id":1},{"id":2}]`)
	d.keys("tab")
	workspaceSelect(d, "$[0].id")
	workspacePairPath(t, a, "$[].id", "$[0].id")
	workspaceCommand(d, "sort.cycle", nil)
	if got := a.curUI().focus.String(); got != "$[2].id" {
		t.Fatalf("sorted view selected %s, want the moved id at $[2].id", got)
	}
	workspacePairPath(t, a, "$[].id", "$[0].id")
	workspaceCommand(d, "history.undo", nil)
	if got := a.curUI().focus.String(); got != "$[0].id" {
		t.Fatalf("undo selected %s, want $[0].id", got)
	}
	workspacePairPath(t, a, "$[].id", "$[0].id")
}

func TestWorkspaceRoutesQueryAcceptance(t *testing.T) {
	if _, err := exec.LookPath("jq"); err != nil {
		t.Skip("jq is needed for the real asynchronous completion route")
	}
	a, d := workspaceDriver(t, pairingFixture)
	d.keys("tab")
	workspaceSelect(d, "orders[2].items[1].sku")
	original := a.cur()
	workspaceCommand(d, "jq.open", nil)
	if !a.jq.ready || !a.jq.ok {
		t.Fatalf("real query completion was not published: %s", a.status)
	}
	stale := values.NewRunToken(values.QueryInput{Slot: a.jqSlot(), Generation: a.jq.gen + 1, Revision: original.Revision()})
	workspaceCommand(d, "jq.result", map[string]any{
		"value": JQResult{Token: stale, Expression: a.jq.expr, Value: "stale"},
	})
	if a.jq.val == "stale" {
		t.Fatal("completion with the wrong generation was accepted")
	}
	if a.paneMarked(winNode(0)) {
		t.Fatal("unverified query rows received a source marker")
	}
	d.keys("enter")
	if a.cur() == original || a.workspace.Snapshot().Scope().Source != bufferRef(a.cur()) {
		t.Fatal("accepting the query did not publish the new buffer's scope")
	}
	d.keys("ctrl+6")
	workspacePairPath(t, a, "orders[].items[].sku", "orders[2].items[1].sku")
}
