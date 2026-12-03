package main

import (
	"strings"
	"testing"
)

// nestedDoc has a string holding JSON and a string holding Markdown.
const nestedDoc = `{"payload": "{\"id\": 7, \"tags\": [\"a\", \"b\"]}", "notes": "# Notes\n\n- one\n- two\n"}`

// TestMarkdownView: selecting the fixture's Markdown child in the
// Documents pane shows it in view 6 (documents.views), which renders its
// heading; 6 opens the view from another one, and g O shows the outline.
func TestMarkdownView(t *testing.T) {
	a, d := docsApp(t, "embedded-page.md", fixture(t), "")
	d.keys("j")
	f := d.frame()
	t.Log("\n" + f)
	if a.active().view != viewMarkdown || !strings.Contains(f, "6 Markdown · embedded-page.md · props.markdown") {
		t.Fatalf("selecting the Markdown document: view %d, want 6", a.active().view)
	}
	if !strings.Contains(f, "│ H") && !strings.Contains(f, " H ") {
		t.Fatalf("view 6 does not render the heading H")
	}
	d.keys("2", "6")
	if a.active().view != viewMarkdown {
		t.Fatalf("6: view %d", a.active().view)
	}
	d.keys("enter", "g", "O") // enter focuses the data window from the Documents pane
	if f := d.frame(); !strings.Contains(f, "Contents") || a.active().md == nil || !a.active().md.m.ShowTOC {
		t.Fatalf("g O does not show the outline:\n%s", f)
	}
}

// TestValueExpand: e on a string holding JSON adds a cast step (json mode)
// at its path, and u takes it back.
func TestValueExpand(t *testing.T) {
	a, d := docsApp(t, "n.json", nestedDoc, "")
	p, _ := ParsePath("$.payload")
	a.curUI().focus = p
	d.keys("tab", "e")
	b := a.cur()
	if len(b.Pipeline) != 1 || b.Pipeline[0].Kind != "cast" || b.Pipeline[0].Mode != "json" || b.Pipeline[0].Path.String() != p.String() {
		t.Fatalf("e: pipeline %+v, want one cast json step at $.payload", b.Pipeline)
	}
	if x, _ := AtPath(a.display(b), p); childCount(x) != 2 {
		t.Fatalf("e: $.payload is %v, want the parsed object", x)
	}
	d.keys("u")
	if len(b.Pipeline) != 0 {
		t.Fatalf("u: pipeline %+v, want empty", b.Pipeline)
	}
}

// TestNestedBadges checks each nested.badges value: Structure and the
// Nested view badge strings holding JSON or Markdown, or not.
func TestNestedBadges(t *testing.T) {
	for _, on := range []bool{true, false} {
		set := `{"nested.badges": false, "nested.inline": false}`
		if on {
			set = `{"nested.inline": false}`
		}
		_, d := docsApp(t, "n.json", nestedDoc, set)
		f := d.frame()
		if got := strings.Count(f, "⧉ json") >= 2 && strings.Count(f, "¶ md") >= 2; got != on {
			t.Errorf("nested.badges %v: badges in Structure and Nested %v:\n%s", on, got, f)
		}
	}
}

// TestNestedInline checks each nested.inline value: the Nested view lists a
// JSON string's parsed children under it, or not.
func TestNestedInline(t *testing.T) {
	for _, on := range []bool{true, false} {
		set := `{"nested.inline": false}`
		if on {
			set = `{}`
		}
		_, d := docsApp(t, "n.json", nestedDoc, set)
		f := d.frame()
		if got := strings.Contains(f, "id: 7") && strings.Contains(f, "parsed"); got != on {
			t.Errorf("nested.inline %v: preview shown %v:\n%s", on, got, f)
		}
	}
}
