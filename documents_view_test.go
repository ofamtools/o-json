package main

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"ofam.dev/ochazuke/config"
	"ofam.dev/ochazuke/widgets/pathpicker"
)

const threeRecords = "{\"id\":1,\"name\":\"a\"}\n{\"id\":2,\"name\":\"b\"}\n{\"id\":3,\"name\":\"c\"}\n"

// docsApp opens raw as a read-only file buffer named name with settings
// (JSON, "" for the defaults) and drives it at 140x36.
func docsApp(t *testing.T, name, raw, settings string) (*App, *driver) {
	t.Helper()
	set, err := config.LoadSettings([]byte(settings), defaultSettings)
	if err != nil {
		t.Fatal(err)
	}
	b, _ := NewBuffer(name, raw, false)
	a := newApp(Config{FS: pathpicker.OSFS{}, Cwd: t.TempDir(), Settings: set}, b)
	return a, newDriver(a.shell(), 140, 36)
}

func fixture(t *testing.T) string {
	t.Helper()
	raw, err := os.ReadFile("testdata/embedded-page.md")
	if err != nil {
		t.Fatal(err)
	}
	return string(raw)
}

// TestDocumentsPane opens the Markdown fixture: the Documents pane is shown,
// focused and titled with the count, lists the object and its Markdown
// child, and selecting the child moves the focus (and Structure) to the
// string holding it.
func TestDocumentsPane(t *testing.T) {
	a, d := docsApp(t, "embedded-page.md", fixture(t), "")
	f := d.frame()
	t.Log("\n" + f)
	if got := d.sh.State.Pages[pageID].FocusID; got != nodeDocs {
		t.Fatalf("focus %q, want the Documents pane", got)
	}
	for _, want := range []string{"Documents · 1 found · text", "{} x", "¶ props.markdown"} {
		if !strings.Contains(f, want) {
			t.Fatalf("frame lacks %q", want)
		}
	}
	d.keys("j")
	want, _ := ParsePath("$.props.markdown")
	if got := a.curUI().focus.String(); got != want.String() {
		t.Fatalf("j on the Markdown child: focus %s, want $.props.markdown", got)
	}
	rows := a.structRows(a.cur())
	if r := rows[a.curUI().cursor]; r.s.Name != "markdown" {
		t.Fatalf("Structure did not follow: row %q", r.s.Name)
	}
	d.keys("g", "f")
	if b := a.cur(); len(a.ring.List()) != 2 || !strings.HasPrefix(b.RawText, "# H") || !strings.Contains(b.Name, "embedded-page.md ›") {
		t.Fatalf("g f: buffers %d, current %q %q", len(a.ring.List()), b.Name, b.RawText)
	}
}

// TestDocumentsJSONL lists one record per line, focused, and ] d moves the
// data focus to the next record from any pane.
func TestDocumentsJSONL(t *testing.T) {
	a, d := docsApp(t, "r.jsonl", threeRecords, "")
	if !strings.Contains(d.frame(), "Documents · 3 records · JSONL") || d.sh.State.Pages[pageID].FocusID != nodeDocs {
		t.Fatalf("JSONL is not listed focused:\n%s", d.frame())
	}
	if n := len(a.docRows(a.cur())); n != 3 {
		t.Fatalf("%d rows, want 3", n)
	}
	d.keys("tab", "]", "d")
	if got, want := a.curUI().focus.String(), (Path{pathIdx(1)}).String(); got != want {
		t.Fatalf("] d: focus %s, want $[1]", got)
	}
}

// TestDocumentsPaneSetting checks each documents.pane value: off is
// today's frame (plain JSON under auto looks the same), and the pane shows
// for text and JSONL as each value says.
func TestDocumentsPaneSetting(t *testing.T) {
	text, jsonl := fixture(t), threeRecords
	for _, c := range []struct {
		pane       string
		text, list bool // shown for text, for JSONL
	}{{"off", false, false}, {"auto", true, true}, {"text", true, false}, {"always", true, true}} {
		set := `{"documents.pane": "` + c.pane + `"}`
		_, dt := docsApp(t, "p.md", text, set)
		_, dl := docsApp(t, "r.jsonl", jsonl, set)
		if got := strings.Contains(dt.frame(), "Documents ·"); got != c.text {
			t.Errorf("documents.pane %s: shown for text %v, want %v", c.pane, got, c.text)
		}
		if got := strings.Contains(dl.frame(), "Documents ·"); got != c.list {
			t.Errorf("documents.pane %s: shown for JSONL %v, want %v", c.pane, got, c.list)
		}
		if c.pane == "off" && dl.sh.State.Pages[pageID].FocusID != nodeTree {
			t.Errorf("documents.pane off: focus %s, want the tree", dl.sh.State.Pages[pageID].FocusID)
		}
	}
	_, off := docsApp(t, "o.json", smokeDoc, `{"documents.pane": "off"}`)
	_, auto := docsApp(t, "o.json", smokeDoc, "")
	if off.frame() != auto.frame() {
		t.Fatalf("plain JSON differs between documents.pane off and auto:\n%s\n%s", off.frame(), auto.frame())
	}
}

// TestDocumentsFocusSetting: documents.focus true focuses the pane on open,
// false keeps today's Structure focus.
func TestDocumentsFocusSetting(t *testing.T) {
	for v, want := range map[string]string{"true": nodeDocs, "false": nodeTree} {
		_, d := docsApp(t, "p.md", fixture(t), `{"documents.focus": `+v+`}`)
		if got := d.sh.State.Pages[pageID].FocusID; got != want {
			t.Errorf("documents.focus %s: focus %s, want %s", v, got, want)
		}
	}
}

// TestDocumentsScopeBuffer: with documents.scope buffer, selecting a
// document opens it as its own buffer and the pane keeps the source's list.
func TestDocumentsScopeBuffer(t *testing.T) {
	a, d := docsApp(t, "r.jsonl", threeRecords, `{"documents.scope": "buffer"}`)
	d.keys("j")
	if n := len(a.ring.List()); n != 2 || !strings.Contains(a.cur().Name, "r.jsonl ›") {
		t.Fatalf("buffers %d, current %q", n, a.cur().Name)
	}
	if v, _ := a.cur().Value.(Object); v == nil && a.cur().Value == nil {
		t.Fatalf("the document buffer has no value: %v", a.cur().ParseErr)
	}
	if !strings.Contains(d.frame(), "Documents · 3 records") || d.sh.State.Pages[pageID].FocusID != nodeDocs {
		t.Fatalf("the pane does not keep the source's list:\n%s", d.frame())
	}
}

// TestDocumentsSave: saving extracted text over its own file follows
// documents.save; new refuses (the app then asks for a path) and leaves the
// file alone, splice writes the documents back into their spans.
func TestDocumentsSave(t *testing.T) {
	raw := fixture(t)
	for _, mode := range []string{"new", "splice"} {
		path := filepath.Join(t.TempDir(), "page.md")
		if err := os.WriteFile(path, []byte(raw), 0o644); err != nil {
			t.Fatal(err)
		}
		a, _ := docsApp(t, path, raw, `{"documents.save": "`+mode+`"}`)
		b := a.cur()
		b.Editable = true
		b.SetRaw(strings.Replace(raw, `"wrap":true`, `"wrap": false`, 1))
		err := b.Save("", "")
		got, _ := os.ReadFile(path)
		switch mode {
		case "new":
			if !errors.Is(err, ErrNoPath) || string(got) != raw {
				t.Fatalf("new: err %v, file changed %v", err, string(got) != raw)
			}
		case "splice":
			if err != nil || !strings.HasPrefix(string(got), "# Page export") || !strings.Contains(string(got), `"wrap":false}`) || !strings.Contains(string(got), "- empty: {} and []") {
				t.Fatalf("splice: err %v, file:\n%s", err, got)
			}
		}
	}
	a, _ := docsApp(t, "p.md", raw, "")
	if in := jqInput(a.cur()); !strings.HasPrefix(in, "{") {
		t.Fatalf("jq reads the text around the documents: %q", in)
	}
}

// TestBufferPaste: g p opens the clipboard as a buffer through the same
// scan, and the pane lists what it found.
func TestBufferPaste(t *testing.T) {
	old := pasterFor
	defer func() { pasterFor = old }()
	clip := fixture(t)
	pasterFor = func() func() (string, error) { return func() (string, error) { return clip, nil } }
	a, d := docsApp(t, "o.json", smokeDoc, "")
	d.keys("g", "p")
	b := a.cur()
	if b.Name != "[clipboard]" || !b.Extracted || len(a.ring.List()) != 2 {
		t.Fatalf("paste: %q extracted %v buffers %d · %s", b.Name, b.Extracted, len(a.ring.List()), a.status)
	}
	if d.sh.State.Pages[pageID].FocusID != nodeDocs || !strings.Contains(d.frame(), "Documents · 1 found · text") {
		t.Fatalf("the pasted documents are not listed focused:\n%s", d.frame())
	}
}
