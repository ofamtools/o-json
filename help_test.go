package main

import (
	"strings"
	"testing"

	"ofam.dev/ochazuke/config"
	"ofam.dev/ochazuke/widgets/bindings"
	"ofam.dev/ochazuke/widgets/pathpicker"
)

// TestHelpWindowMoves drives the ? window through the real keymap and
// renderer: the library's motions move and scroll it, and / filters it.
func TestHelpWindowMoves(t *testing.T) {
	b, err := NewBuffer("f.json", smokeDoc, false)
	if err != nil {
		t.Fatal(err)
	}
	a := newApp(Config{FS: pathpicker.OSFS{}, Cwd: t.TempDir()}, b)
	d := newDriver(a.shell(), 120, 30)
	d.keys("?")
	m, _ := modalData(d.sh.State, modalHelp).(*bindings.Help)
	if m == nil || !strings.Contains(d.frame(), "esc close help · / filter · j move down") {
		t.Fatalf("? did not open help with its footer:\n%s", d.frame())
	}
	if _, ok := m.Find(func(entry bindings.HelpEntry) bool { return entry.Verb() == "view.table" }); !ok {
		t.Fatal("table view command is missing from help")
	}
	first, _ := m.Tree.Focused()
	last := len(m.Tree.Flatten()) - 1
	for _, step := range []struct {
		keys []string
		sel  int
	}{
		{[]string{"j", "j"}, first.Index + 2},
		{[]string{"G"}, last},
		{[]string{"g", "g"}, 0},
		{[]string{"ctrl+d"}, a.helpRows() / 2},
		{[]string{"ctrl+u"}, 0},
	} {
		d.keys(step.keys...)
		row, ok := m.Tree.Focused()
		if !ok || row.Index != step.sel {
			t.Fatalf("%v: selected %d, want %d\n%s", step.keys, row.Index, step.sel, d.frame())
		}
	}
	d.keys("/")
	d.typeText("shape.k")
	d.keys("enter")
	if f := d.frame(); !strings.Contains(f, "shape.keyby") || strings.Contains(f, "view.table") || d.sh.State.ActiveFrame().Mode != modeHelp {
		t.Fatalf("/ filter: mode %s\n%s", d.sh.State.ActiveFrame().Mode, f)
	}
}

// TestHelpHintsOff: help.hints false drops the help window's key footer.
func TestHelpHintsOff(t *testing.T) {
	b, err := NewBuffer("f.json", smokeDoc, false)
	if err != nil {
		t.Fatal(err)
	}
	set, err := config.LoadSettings([]byte(`{"help.hints": false}`), defaultSettings)
	if err != nil {
		t.Fatal(err)
	}
	d := newDriver(newApp(Config{FS: pathpicker.OSFS{}, Cwd: t.TempDir(), Settings: set}, b).shell(), 120, 30)
	d.keys("?")
	if f := d.frame(); !strings.Contains(f, "Help · keys active where you were") || strings.Contains(f, "esc close help") {
		t.Fatalf("help.hints false:\n%s", f)
	}
}
