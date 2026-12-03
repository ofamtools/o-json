package main

import (
	"errors"
	"os"
	"testing"
)

type docWant struct {
	kind, origin, label string
	line, col           int
	src                 string // raw[Start:End]
}

func TestScanDocuments(t *testing.T) {
	page, err := os.ReadFile("testdata/embedded-page.md")
	if err != nil {
		t.Fatal(err)
	}
	cases := []struct {
		name      string
		raw       string
		jsonl     bool
		extracted bool
		want      []docWant
		value     string // FormatJSON of the parsed value
	}{
		{
			name:  "pure JSON is one whole document",
			raw:   "  {\"id\":\"a\",\"n\":1}\n",
			want:  []docWant{{"object", OriginWhole, "a", 1, 3, `{"id":"a","n":1}`}},
			value: `{"id":"a","n":1}`,
		},
		{
			name:  "JSONL is one record per line with its span",
			raw:   "{\"name\":\"one\"}\n\n  [1,2]\n",
			jsonl: true,
			want: []docWant{
				{"object", OriginRecord, "one", 1, 1, `{"name":"one"}`},
				{"array", OriginRecord, "2 items", 3, 3, `[1,2]`},
			},
			value: `[{"name":"one"},[1,2]]`,
		},
		{
			name:      "Markdown with one object is that object",
			raw:       string(page),
			extracted: true,
			want: []docWant{{"object", OriginEmbedded, "x", 5, 9,
				`{"id":"x","kind":"markdown","props":{"markdown":"# H\n\n- a\n","wrap":true}}`}},
			value: `{"id":"x","kind":"markdown","props":{"markdown":"# H\n\n- a\n","wrap":true}}`,
		},
		{
			name:      "text with several, a fence, braces in strings and an empty []",
			raw:       "see {\"a\":\"}{\"} and []\n```json\n{\"title\":\"T\"}\n```\nbroken {x {\"b\":2}}\n",
			extracted: true,
			want: []docWant{
				{"object", OriginEmbedded, "1 key", 1, 5, `{"a":"}{"}`},
				{"object", OriginEmbedded, "T · ```json", 3, 1, `{"title":"T"}`},
				{"object", OriginEmbedded, "1 key", 5, 11, `{"b":2}`},
			},
			value: `[{"a":"}{"},{"title":"T"},{"b":2}]`,
		},
		{
			name:      "brackets glued to an identifier are index or label suffixes, not documents",
			raw:       "```mermaid\nA[\"x\"] --> B[\"y\"]\n```\nv = arr[\"k\"] f(1)[0] {\"id\":\"r\"} root:{\"n\":1}\n",
			extracted: true,
			want: []docWant{
				{"object", OriginEmbedded, "r", 4, 22, `{"id":"r"}`},
				{"object", OriginEmbedded, "1 key", 4, 38, `{"n":1}`},
			},
			value: `[{"id":"r"},{"n":1}]`,
		},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			p, err := ParseInput(c.raw, "", ScanOptions{})
			if err != nil {
				t.Fatal(err)
			}
			if p.JSONL != c.jsonl || p.Extracted != c.extracted {
				t.Fatalf("JSONL, Extracted = %v, %v; want %v, %v", p.JSONL, p.Extracted, c.jsonl, c.extracted)
			}
			if got, _ := FormatJSON(p.Value, false); string(got) != c.value {
				t.Fatalf("value = %s, want %s", got, c.value)
			}
			if len(p.Docs) != len(c.want) {
				t.Fatalf("got %d documents, want %d: %+v", len(p.Docs), len(c.want), p.Docs)
			}
			for i, w := range c.want {
				d := p.Docs[i]
				got := docWant{d.Kind, d.Origin, d.Label, d.Line, d.Col, c.raw[d.Start:d.End]}
				if got != w || d.Index != i || d.Parent != -1 {
					t.Errorf("doc %d = %+v (index %d parent %d), want %+v", i, got, d.Index, d.Parent, w)
				}
			}
		})
	}

	t.Run("no JSON found keeps the parse error", func(t *testing.T) {
		raw := "# Title\n\nno json, only {prose} and [1\n"
		_, want := ParseJSON(raw)
		_, _, err := ParseFormat(raw, "")
		if err == nil || err.Error() != want.Error() {
			t.Fatalf("err = %v, want %v", err, want)
		}
		if _, err := ParseInput(raw, "embedded", ScanOptions{}); !errors.Is(err, ErrNoDocuments) {
			t.Fatalf("embedded err = %v, want ErrNoDocuments", err)
		}
	})
}

func TestParseFormatExtract(t *testing.T) {
	const text = "notes: {\"a\":1}\n"
	const half = "{\"a\": {\"b\":1}" // half-typed JSON starting with {
	for _, mode := range []string{ExtractAuto, ExtractAlways, ExtractOff} {
		t.Run(mode, func(t *testing.T) {
			opts := ScanOptions{Extract: mode}
			p, err := ParseInput(text, "", opts)
			if (err == nil) != (mode != ExtractOff) {
				t.Fatalf("text: err = %v", err)
			}
			if _, today := ParseJSON(text); mode == ExtractOff && err.Error() != today.Error() {
				t.Fatalf("off: err = %v, want today's %v", err, today)
			}
			if err == nil && !p.Extracted {
				t.Fatal("text input not marked Extracted")
			}
			p, err = ParseInput(half, "", opts)
			if mode == ExtractAlways {
				// always extracts even text that starts with {: the inner object
				if err != nil || len(p.Docs) != 1 || half[p.Docs[0].Start:p.Docs[0].End] != `{"b":1}` {
					t.Fatalf("always: %+v, %v", p.Docs, err)
				}
				return
			}
			if _, today := ParseJSON(half); err == nil || err.Error() != today.Error() {
				t.Fatalf("half-typed JSON: err = %v (%+v), want today's %v", err, p.Docs, today)
			}
		})
	}
}
