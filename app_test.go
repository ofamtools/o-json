package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"

	"ofam.dev/ochazuke/core"
	"ofam.dev/ochazuke/widgets/pathpicker"
)

// TestSmoke replays the scripted session through the real keymap, engine,
// shell and renderer; every requested behavior has a check there. The given
// fixture holds the relational oracle: 20 records flatten (left join) to 40
// rows at the orders[].items[] grain, without the shallower tags[].
func TestSmoke(t *testing.T) {
	var out strings.Builder
	if err := runSmoke(&out, "testdata/nested.json"); err != nil {
		t.Fatalf("%v\n%s", err, out.String())
	}
	s := out.String()
	if !strings.Contains(s, "ok   F flattens the given file to 40 rows") {
		t.Fatalf("nested.json is not 40 rows:\n%s", s)
	}
	header := s[strings.Index(s, "with header ")+len("with header "):]
	header = header[:strings.IndexByte(header, '\n')]
	if !strings.Contains(header, ",sku,qty,") || !strings.Contains(header, "orders.id") || strings.Contains(header, "tags") {
		t.Fatalf("csv header %q", header)
	}
	if !strings.Contains(s, "csv   row 1: 1,Ada A,") {
		t.Fatalf("first csv row:\n%s", s)
	}
}

// TestReadOnlyNeverWrites drives every save and edit path a read-only file
// offers and checks the file and its folder stay as they were.
func TestReadOnlyNeverWrites(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "f.json")
	raw := `{"a":[{"b":1},{"b":2}]}`
	if err := os.WriteFile(path, []byte(raw), 0o644); err != nil {
		t.Fatal(err)
	}
	b, err := NewBuffer(path, raw, false)
	if err != nil {
		t.Fatal(err)
	}
	a := newApp(Config{FS: pathpicker.OSFS{}, Cwd: dir}, b)
	d := newDriver(a.shell(), 120, 30)
	d.keys("4", "tab", "i")
	d.typeText("zz")
	d.keys("esc", "esc", "ctrl+s")
	if !strings.Contains(a.status, "READ-ONLY") {
		t.Errorf("ctrl+s status %q", a.status)
	}
	d.keys(":")
	d.typeText("w " + path)
	d.keys("enter", "esc", "tab", "g", "g", "F", "ctrl+s", "esc", "esc")
	got, _ := os.ReadFile(path)
	ents, _ := os.ReadDir(dir)
	if string(got) != raw || b.RawText != raw || b.Dirty || len(ents) != 1 {
		t.Fatalf("read-only wrote: file %q raw %q dirty %v entries %d (status %q)", got, b.RawText, b.Dirty, len(ents), a.status)
	}
}

// TestScanJSON maps every value of a text, JSONL included, to its path and
// byte range, so pretty, KV and raw views agree on the focus.
func TestScanJSON(t *testing.T) {
	src := `{"a": [1, {"b c": true}], "d": "x"}`
	got := map[string]string{}
	for _, sp := range scanJSON(src) {
		got[sp.path.String()] = src[sp.start:sp.end]
	}
	for path, want := range map[string]string{"$": src, "a[1]": `{"b c": true}`, "d": `"x"`} {
		if got[path] != want {
			t.Errorf("%s = %q, want %q (all: %v)", path, got[path], want, got)
		}
	}
	lines := scanJSON("{\"k\": 1}\n{\"k\": 2}\n")
	if n := len(lines); n != 4 || lines[3].path.String() != "$[1].k" {
		t.Errorf("JSONL spans = %d, last %v", n, lines[n-1].path)
	}
}

func TestParseStatus(t *testing.T) {
	for raw, want := range map[string]string{
		`{"foo": `:            "incomplete JSON: line 1, col 9",
		"{\n  \"a\": 1,\n  x": "invalid JSON: line 3, col 3",
	} {
		if got := parseStatus(raw, nil); got != want {
			t.Errorf("parseStatus(%q) = %q, want %q", raw, got, want)
		}
	}
}

// TestPaneFocusCycle walks tab and shift+tab over the panes in the order
// ochazuke draws them: two focusables (tree, one data window), then three
// (a split adds a window, which joins the cycle with no code of its own).
// pane.focus finds a pane by its facts, and a scoped row binds only there.
func TestPaneFocusCycle(t *testing.T) {
	b, err := NewBuffer("f.json", smokeDoc, false)
	if err != nil {
		t.Fatal(err)
	}
	a := newApp(Config{FS: pathpicker.OSFS{}, Cwd: t.TempDir()}, b)
	d := newDriver(a.shell(), 140, 36)
	focus := func() string { return d.sh.State.Pages[pageID].FocusID }
	backTab := tea.KeyPressMsg{Code: tea.KeyTab, Mod: tea.ModShift}
	walk := func(label string, want ...string) {
		t.Helper()
		var got []string
		for _, w := range want {
			if w == "<" {
				d.send(backTab)
				continue
			}
			if w == ">" {
				d.keys("tab")
				continue
			}
			got = append(got, focus())
			if focus() != w {
				t.Fatalf("%s: focus %v, want %v (order %v)", label, got, want, d.sh.State.Layout.FocusOrder)
			}
		}
	}
	walk("two panes", "tree", ">", "win0", ">", "tree", "<", "win0", "<", "tree")

	d.keys("2", "tab", "v")
	if a.active().anchor < 0 {
		t.Fatal("v in the nested view did not start a visual selection")
	}
	d.keys("v", "space")
	if len(a.curUI().sel) != 0 {
		t.Fatal("space bound outside the tree scope")
	}

	d.keys("ctrl+w", "v")
	walk("three panes", "win1", ">", "tree", ">", "win0", ">", "win1", "<", "win0", "<", "tree", "<", "win1")
	d.keys("tab", "tab")
	if focus() != "win0" || a.win != 0 {
		t.Fatalf("a focused window is the active one: focus %s win %d", focus(), a.win)
	}
	for _, tc := range []struct{ pane, want string }{{"structure", "tree"}, {"data", "win0"}} {
		d.send(core.CommandEvent{Command: core.Command{ID: "pane.focus", Args: map[string]any{"pane": tc.pane}}})
		if focus() != tc.want {
			t.Errorf("pane.focus %s: focus %s, want %s", tc.pane, focus(), tc.want)
		}
	}
	d.keys("ctrl+w", "o")
	walk("back to two", "win0", ">", "tree", ">", "win0")
}
