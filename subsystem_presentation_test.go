package main

import (
	"encoding/json"
	"fmt"
	"maps"
	"reflect"
	"slices"
	"strings"
	"testing"

	"github.com/charmbracelet/x/ansi"
	"ofam.dev/ochazuke/core"
	"ofam.dev/ochazuke/layout"
	"ofam.dev/ochazuke/traits"
	"ofam.dev/ochazuke/ui"
)

func TestPresentationDeepPreviewIdentity(t *testing.T) {
	app, driver := newV120Driver(t, `{"orders":[{"items":[]},{"items":[{"[]":null},{"[]":null}]},{"items":[{"[]":null}]}]}`)
	if !treeWalkTo(app, driver, `orders[].items[]["[]"]`) {
		t.Fatal("could not reach literal [] key in Structure")
	}
	driver.keys("2")
	b, w := app.cur(), app.active()
	preview, ok := app.deepTreePreview(b)
	if !ok || len(preview.elements) != 3 {
		t.Fatalf("preview = %#v, %v", preview, ok)
	}
	if _, ok := app.nestedPathAt(w, b, 0); ok {
		t.Fatal("synthetic collection heading has a source path")
	}
	for _, want := range []string{
		`orders[1].items[0]["[]"]`, `orders[1].items[1]["[]"]`, `orders[2].items[0]["[]"]`,
	} {
		path := MustPath(want)
		w.open[path[:len(path)-1].String()] = true
		row, found, fallback := app.nestedRowFor(w, b, path)
		got, real := app.nestedPathAt(w, b, row)
		if !found || fallback || !real || row <= 0 || got.String() != want {
			t.Fatalf("concrete %q mapped to row %d, %s (%t %t %t)", want, row, got, found, fallback, real)
		}
		for _, kv := range []bool{false, true} {
			doc := previewDoc(preview, kv)
			line, _, found := doc.focusLines(path)
			mapped, real := doc.exactLinePath(line)
			if !found || !real || mapped.String() != want {
				t.Fatalf("KV=%t, line %d path = %s, want %s", kv, line, mapped, want)
			}
		}
	}
	root := app.view(driver.sh.State)
	node := root.ByID(winNode(0))
	if selected, ok := node.Props["selected"].(int); !ok || selected <= 0 {
		t.Fatalf("paired deep selection = %v, want a real source row", node.Props["selected"])
	}
	t.Run("empty", func(t *testing.T) {
		a, d := newV120Driver(t, `{"orders":[{"items":[]},{"items":[]}]}`)
		if !treeWalkTo(a, d, "orders[].items") {
			t.Fatal("could not reach empty collection")
		}
		d.keys("2")
		root := a.view(d.sh.State)
		node := root.ByID(winNode(0))
		if _, ok := node.Props["selected"]; ok {
			t.Fatalf("empty preview selects synthetic heading: %v", node.Props["selected"])
		}
		if _, ok := a.nestedPathAt(a.active(), a.cur(), 0); ok {
			t.Fatal("empty preview heading reports a source location")
		}
	})

}

func TestPresentationFocusRoles(t *testing.T) {
	app, driver := newV120Driver(t, `{"orders":[{"sku":"first"},{"sku":"second"}]}`)
	if !treeWalkTo(app, driver, "orders[].sku") {
		t.Fatal("could not reach SKU in Structure")
	}
	driver.keys("1", "tab", "j")
	assertPresentationFocus(t, app, driver, winNode(0), nodeTree)
	driver.keys("tab")
	assertPresentationFocus(t, app, driver, nodeTree, winNode(0))
	n := app.view(driver.sh.State)
	if want := 1; n.ByID(winNode(0)).Props["selected"] != want {
		t.Fatalf("handoff selected row = %v, want instance row %d", n.ByID(winNode(0)).Props["selected"], want)
	}
	if _, present := n.ByID(winNode(0)).Props["selectedCol"]; present {
		t.Fatal("inactive table supplies a selected-cell style")
	}
}

func assertPresentationFocus(t *testing.T, app *App, d *driver, focus, pair string) {
	t.Helper()
	s := d.sh.State
	if got := s.ActiveFrame().FocusID; got != focus {
		t.Fatalf("runtime focus = %q, want %q", got, focus)
	}
	frame, solved := d.sh.Renderer.Render(app.view(s), d.sh.Theme, focus, s.Width, s.Height)
	if got := d.sh.Theme.Color("focus"); got != "#f59e0b" {
		t.Fatalf("focus theme role = %s, want gold", got)
	}
	gold := presentationRGB(t, "38", d.sh.Theme.Color("focus"))
	focusRect, pairRect := solved.Rects[focus], solved.Rects[pair]
	lines := strings.Split(frame.ANSI, "\n")
	focusChrome := ansi.Cut(lines[focusRect.Y], focusRect.X, focusRect.X+focusRect.W)
	pairChrome := ansi.Cut(lines[pairRect.Y], pairRect.X, pairRect.X+pairRect.W)
	if !presentationStyleOnCells(focusChrome, func(s string) bool { return strings.Contains(s, gold) }) ||
		presentationStyleOnCells(pairChrome, func(s string) bool { return strings.Contains(s, gold) }) {
		t.Fatalf("focus chrome %q, inactive chrome %q", focusChrome, pairChrome)
	}
	marker := selectedPresentationItem(t, solved.Items[pair])
	row := strings.Split(frame.ANSI, "\n")[marker.Rect.Y]
	cut := ansi.Cut(row, marker.Rect.X, marker.Rect.X+marker.Rect.W)
	style := d.sh.Theme.Tone("selected.inactive")
	bg := presentationRGB(t, "48", style.Bg)
	if style.Bold || !presentationStyleOnCells(cut, func(s string) bool { return strings.Contains(s, bg) }) ||
		presentationStyleOnCells(cut, func(s string) bool { return strings.Contains(s, gold) }) {
		t.Fatalf("inactive %s row %d style = %q", pair, marker.Index, cut)
	}
	if presentationStyleOnCells(cut, func(s string) bool {
		return strings.HasPrefix(s, "\x1b[1;") || s == "\x1b[1m"
	}) {
		t.Fatalf("inactive %s row %d is bold: %q", pair, marker.Index, cut)
	}
}

// A sliced line may carry control sequences from the bordering pane with
// no cells after them. Only count styles that actually paint a cell.
func presentationStyleOnCells(line string, matches func(string) bool) bool {
	style, pos := "", 0
	for _, escape := range ansiRe.FindAllStringIndex(line, -1) {
		if escape[0] > pos && matches(style) {
			return true
		}
		style, pos = line[escape[0]:escape[1]], escape[1]
	}
	return pos < len(line) && matches(style)
}

func selectedPresentationItem(t *testing.T, set layout.ItemSet) layout.Item {
	t.Helper()
	for _, item := range set.Items {
		if item.Index == set.Cursor {
			return item
		}
	}
	t.Fatalf("selection %d not visible in %#v", set.Cursor, set.Items)
	return layout.Item{}
}

func presentationRGB(t *testing.T, channel, hex string) string {
	t.Helper()
	var r, g, b uint8
	if n, err := fmt.Sscanf(hex, "#%02x%02x%02x", &r, &g, &b); n != 3 || err != nil {
		t.Fatalf("expected truecolor, got %q (%v)", hex, err)
	}
	return fmt.Sprintf("%s;2;%d;%d;%d", channel, r, g, b)
}

func TestPresentationViewIsPure(t *testing.T) {
	app, driver := newV120Driver(t, `{"items":[{"md":"# Heading\n\nA body","id":1},{"id":2}]}`)
	if !treeWalkTo(app, driver, "items[].md") {
		t.Fatal("could not reach Markdown sample")
	}
	for _, view := range []string{"1", "2", "3", "6"} {
		t.Run(view, func(t *testing.T) {
			driver.keys(view)
			b, w := app.cur(), app.active()
			u := app.viewBufferUI(b)
			beforeWindow, beforeUI := *w, *u
			beforeBuffer, beforeScan := presentationObserveBuffer(b)
			beforeWindow.open, beforeUI.open = maps.Clone(w.open), maps.Clone(u.open)
			beforeMarkdown := fmt.Sprintf("%#v", w.md)
			if w.md != nil {
				beforeMarkdown += fmt.Sprintf("%#v", w.md.m)
			}
			beforeW, beforeH := app.w, app.h
			beforeEffects := slices.Clone(driver.sh.LastEffects)
			s := driver.sh.State
			s.Width, s.Height = s.Width-9, s.Height+3
			var projected []byte
			for i := range 3 {
				root := app.view(s)
				data, err := json.Marshal(root)
				if err != nil {
					t.Fatal(err)
				}
				if i > 0 && string(data) != string(projected) {
					t.Fatal("repeated View changed the node projection")
				}
				projected = data
				driver.sh.Renderer.Render(root, driver.sh.Theme, s.ActiveFrame().FocusID, s.Width, s.Height)
			}
			afterMarkdown := fmt.Sprintf("%#v", w.md)
			if w.md != nil {
				afterMarkdown += fmt.Sprintf("%#v", w.md.m)
			}
			afterBuffer, afterScan := presentationObserveBuffer(b)
			if !reflect.DeepEqual(beforeWindow, *w) {
				t.Error("View or Render changed the window")
			}
			if beforeScan != afterScan || !reflect.DeepEqual(beforeBuffer, afterBuffer) {
				t.Error("View or Render changed the buffer")
			}
			if !reflect.DeepEqual(beforeUI, *u) || beforeMarkdown != afterMarkdown {
				t.Error("View or Render changed the published UI state")
			}
			if app.w != beforeW || app.h != beforeH || !reflect.DeepEqual(beforeEffects, driver.sh.LastEffects) {
				t.Error("View or Render changed session dimensions or effects")
			}
		})
	}
}

func presentationObserveBuffer(b *Buffer) (Buffer, uintptr) {
	snapshot := *b
	// DeepEqual reports non-nil functions as different even when identical.
	scan := reflect.ValueOf(snapshot.Scan.Nested).Pointer()
	snapshot.Scan.Nested = nil
	return snapshot, scan
}

func TestPresentationTrail(t *testing.T) {
	const longKey = "an_ancestor_label_far_too_long_for_either_panel_at_this_width"
	target := "root." + longKey + ".middle.leaf"
	raw := fmt.Sprintf(`{"root":{%q:{"middle":{"leaf":421}}}}`, longKey)
	b, err := NewBuffer("trail.json", raw, false)
	if err != nil {
		t.Fatal(err)
	}
	copied := ""
	app := newApp(Config{Copy: func(s string) error { copied = s; return nil }}, b)
	driver := newDriver(app.shell(), 65, 22)
	if !treeWalkTo(app, driver, target) {
		t.Fatal("could not reach trail leaf")
	}
	s := driver.sh.State
	root := app.view(s)
	crumbs := ui.TrailAt(root, nodeTree)
	if len(crumbs) != 5 || crumbs[0].Label != "$" || crumbs[len(crumbs)-1].Label != "leaf" {
		t.Fatalf("trail endpoints = %#v", crumbs)
	}
	for _, placement := range []string{ui.TrailHeader, ui.TrailTitle, ui.TrailOff} {
		r := ui.NewRenderer(1)
		r.Trail.Placement = placement
		f, _ := r.Render(root, driver.sh.Theme, nodeTree, s.Width, s.Height)
		line := "$ › … › leaf"
		if got := strings.Contains(ansi.Strip(f.ANSI), line); got != (placement != ui.TrailOff) {
			t.Fatalf("placement %s, endpoint trail visibility %t:\n%s", placement, got, ansi.Strip(f.ANSI))
		}
	}
	driver.send(core.CommandEvent{Command: core.Command{
		ID: "yank.path", Actor: core.Actor{Kind: "user"},
	}})
	if copied != target {
		t.Fatalf("full copied path = %q, want %q", copied, target)
	}
	driver.send(core.CommandEvent{Command: core.Command{
		ID: traits.CmdTrailTo, Args: map[string]any{"level": 1}, Actor: core.Actor{Kind: "user"},
	}})
	if got := ui.TrailAt(app.view(driver.sh.State), nodeTree); len(got) != 2 || got[1].Label != "root" {
		t.Fatalf("activated root ancestor leaves trail %#v", got)
	}
}

func TestPresentationOverlayFocusIsolation(t *testing.T) {
	app, driver := newV120Driver(t, `{"x":[1,2,3]}`)
	driver.keys("j")
	before := app.viewBufferUI(app.cur()).cursor
	driver.keys("?")
	for _, key := range []string{"tab", "j", "l", "space"} {
		s := driver.sh.State
		root := app.view(s)
		trap := ui.FocusTrap(&root)
		if trap == nil || trap.ID != "help.overlay" || !ui.InFocusTrap(root, s.ActiveFrame().FocusID) {
			t.Fatalf("key %s: trap/focus = %#v / %s", key, trap, s.ActiveFrame().FocusID)
		}
		for _, f := range ui.ContextChain(root, s.ActiveFrame().FocusID, nil) {
			if f.Scope == "page" || f.Scope == scopeTree {
				t.Fatalf("key %s: background scope %s in isolated context", key, f.Scope)
			}
		}
		driver.keys(key)
	}
	if got := app.viewBufferUI(app.cur()).cursor; got != before {
		t.Fatalf("background cursor moved from %d to %d", before, got)
	}
	driver.keys("esc")
	if got := driver.sh.State.ActiveFrame().FocusID; got != nodeTree {
		t.Fatalf("closing help restores focus %s, want %s", got, nodeTree)
	}
}
