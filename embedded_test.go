package main

import "testing"

func TestDetectEmbedded(t *testing.T) {
	o := DefaultEmbeddedOptions()
	cases := []struct {
		name, in, want string
	}{
		{"stringified object", `{"a":1,"b":[2]}`, EmbeddedJSON},
		{"stringified array with space", "  [1, 2]\n", EmbeddedJSON},
		{"broken json", `{"a":`, EmbeddedNone},
		{"json scalar", `42`, EmbeddedNone},
		{"markdown", "# H\n\n- a\n- b\n\n**bold** [l](u)\n", EmbeddedMarkdown},
		{"list only", "- a\n- b\n", EmbeddedMarkdown},
		{"plain short", "hello world", EmbeddedNone},
		{"plain multiline", "one\ntwo", EmbeddedNone},
		{"heading without newline", "# H", EmbeddedNone},
	}
	for _, c := range cases {
		if got, _ := DetectEmbedded(c.in, o); got != c.want {
			t.Errorf("%s: got %q want %q", c.name, got, c.want)
		}
	}
	off := o
	off.JSON, off.Markdown = false, false
	if k, _ := DetectEmbedded(`{"a":1}`, off); k != EmbeddedNone {
		t.Errorf("detection off still found %q", k)
	}
	small := o
	small.MaxBytes = 3
	if k, _ := DetectEmbedded(`{"a":1}`, small); k != EmbeddedNone {
		t.Errorf("maxBytes ignored: %q", k)
	}
}

func TestNestedDocuments(t *testing.T) {
	o := DefaultEmbeddedOptions()
	v := MustParse(`{"id":"x","kind":"markdown","props":{"markdown":"# H\n\n- a\n- b\n\n**bold** [l](u)\n","wrap":true}}`)
	docs := NestedDocuments(v, o)
	if len(docs) != 1 || docs[0].Path.String() != "props.markdown" && docs[0].Path.String() != "$.props.markdown" || docs[0].Kind != EmbeddedMarkdown {
		t.Fatalf("got %+v", docs)
	}

	// Markdown > JSON > Markdown: every level, through the Scan hook.
	inner := MustParse(`{"note":"# Inner\n\n- x\n- y\n"}`)
	o.Scan = func(string) []any { return []any{inner} }
	deep := MustParse(`{"a":"# Top\n\n- p\n- q\n"}`)
	docs = NestedDocuments(deep, o)
	if len(docs) != 3 || docs[0].Kind != EmbeddedMarkdown || docs[1].Kind != EmbeddedJSON || docs[1].Parent != 0 ||
		docs[2].Kind != EmbeddedMarkdown || docs[2].Parent != 1 || docs[2].Path.String() != "note" && docs[2].Path.String() != "$.note" {
		t.Fatalf("chain: %+v", docs)
	}
	o.Depth = 1
	if n := len(NestedDocuments(deep, o)); n != 1 {
		t.Fatalf("depth 1 gave %d docs", n)
	}
}
