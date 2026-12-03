package main

import (
	"strings"
	"testing"

	"ofam.dev/ochazuke/config"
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
	m, _ := modalData(d.sh.State, modalHelp).(*helpModal)
	if m == nil || !strings.Contains(d.frame(), "view.table") || !strings.Contains(d.frame(), "esc close help · / filter · j move down") {
		t.Fatalf("? did not open help with its footer:\n%s", d.frame())
	}
	last := m.t.FilteredCount() - 1
	for _, step := range []struct {
		keys    []string
		sel     int
		visible bool // the first row, view.table, is drawn
	}{
		{[]string{"j", "j"}, 2, true},
		{[]string{"G"}, last, false},
		{[]string{"g", "g"}, 0, true},
		{[]string{"ctrl+d"}, a.helpRows() / 2, true},
		{[]string{"ctrl+u"}, 0, true},
	} {
		d.keys(step.keys...)
		if drawn := strings.Contains(d.frame(), "view.table"); m.t.SelectedIdx != step.sel || drawn != step.visible {
			t.Fatalf("%v: selected %d, want %d; view.table drawn %v, want %v\n%s", step.keys, m.t.SelectedIdx, step.sel, drawn, step.visible, d.frame())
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
	if f := d.frame(); !strings.Contains(f, "view.table") || strings.Contains(f, "esc close help") {
		t.Fatalf("help.hints false:\n%s", f)
	}
}
