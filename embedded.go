package main

import (
	"regexp"
	"strings"

	"ofam.dev/ochazuke/ui"
)

// Kinds of a string value that holds another document.
const (
	EmbeddedNone     = ""
	EmbeddedJSON     = "json"
	EmbeddedMarkdown = "markdown"
)

// EmbeddedOptions are the nested.* settings the detector reads.
type EmbeddedOptions struct {
	JSON     bool // detect JSON in strings (nested.json)
	Markdown bool // detect Markdown in strings (nested.markdown: heuristic)
	Depth    int  // levels of nested documents (nested.depth)
	MaxBytes int  // longest string checked (nested.maxBytes)

	// Scan, when set, finds JSON values written inside Markdown text (fenced
	// blocks or bare objects) so a Markdown > JSON > Markdown chain is walked
	// all the way down. The embedded scanner supplies it; nil finds none.
	Scan func(text string) []any
}

// DefaultEmbeddedOptions are the documented defaults of the nested.* settings.
func DefaultEmbeddedOptions() EmbeddedOptions {
	return EmbeddedOptions{JSON: true, Markdown: true, Depth: 3, MaxBytes: 1 << 20}
}

var (
	mdLinkRe  = regexp.MustCompile(`\[[^\]\n]+\]\([^)\n]+\)`)
	mdListRe  = regexp.MustCompile(`(?m)^[ \t]*(?:[-*+]|\d+[.)])[ \t]+\S`)
	mdFenceRe = regexp.MustCompile("(?m)^[ \t]*(?:```|~~~)")
)

// DetectEmbedded reports what the string s holds: EmbeddedJSON with the
// parsed value when trimmed it starts with { or [ and decodes to an object or
// array, EmbeddedMarkdown (value nil) when the heuristic says so, else
// EmbeddedNone. JSON wins over Markdown.
func DetectEmbedded(s string, opts EmbeddedOptions) (string, any) {
	if opts.MaxBytes > 0 && len(s) > opts.MaxBytes {
		return EmbeddedNone, nil
	}
	if opts.JSON {
		if v, ok := embeddedJSON(s); ok {
			return EmbeddedJSON, v
		}
	}
	if opts.Markdown && looksLikeMarkdown(s) {
		return EmbeddedMarkdown, nil
	}
	return EmbeddedNone, nil
}

// embeddedJSON decodes s when it is exactly one JSON object or array.
func embeddedJSON(s string) (any, bool) {
	t := strings.TrimSpace(s)
	if len(t) < 2 || (t[0] != '{' && t[0] != '[') {
		return nil, false
	}
	v, err := ParseJSON(t)
	if err != nil {
		return nil, false
	}
	switch v.(type) {
	case Object, []any:
		return v, true
	}
	return nil, false
}

// looksLikeMarkdown: the string has a newline and an ATX heading, a code
// fence, a link, or at least two list lines.
func looksLikeMarkdown(s string) bool {
	if !strings.Contains(strings.TrimSpace(s), "\n") {
		return false
	}
	if len(ui.MarkdownHeadings(s)) > 0 || mdFenceRe.MatchString(s) || mdLinkRe.MatchString(s) {
		return true
	}
	return len(mdListRe.FindAllStringIndex(s, 2)) >= 2
}

// NestedDoc is one string value found to hold JSON or Markdown.
type NestedDoc struct {
	Index  int    // position in the walk (document order)
	Parent int    // index of the containing nested doc, -1 for the walked value
	Depth  int    // 1 for strings of the walked value
	Path   Path   // path of the string within its parent (empty for a scanned block)
	Kind   string // EmbeddedJSON or EmbeddedMarkdown
	Text   string // the string (Markdown) or its trimmed JSON text
	Value  any    // the parsed value for JSON, nil for Markdown
}

// NestedDocuments walks every string in v and reports each one that holds
// JSON or Markdown, recursing into parsed JSON and (through opts.Scan) into
// JSON found in Markdown, up to opts.Depth levels. Paths are relative to the
// containing value, so a nested document's strings are reported under it.
func NestedDocuments(v any, opts EmbeddedOptions) []NestedDoc {
	var out []NestedDoc
	walkNested(v, nil, -1, 1, opts, &out)
	return out
}

func walkNested(v any, at Path, parent, depth int, opts EmbeddedOptions, out *[]NestedDoc) {
	if depth > opts.Depth {
		return
	}
	switch t := v.(type) {
	case string:
		kind, val := DetectEmbedded(t, opts)
		if kind == EmbeddedNone {
			return
		}
		d := NestedDoc{Index: len(*out), Parent: parent, Depth: depth, Path: at, Kind: kind, Text: t, Value: val}
		if kind == EmbeddedJSON {
			d.Text = strings.TrimSpace(t)
		}
		*out = append(*out, d)
		if kind == EmbeddedJSON {
			walkNested(val, nil, d.Index, depth+1, opts, out)
		} else if opts.Scan != nil && depth < opts.Depth {
			for _, found := range opts.Scan(t) {
				c := NestedDoc{Index: len(*out), Parent: d.Index, Depth: depth + 1, Kind: EmbeddedJSON, Value: found}
				*out = append(*out, c)
				walkNested(found, nil, c.Index, depth+2, opts, out)
			}
		}
	case Object:
		for _, f := range t {
			walkNested(f.Value, append(append(Path{}, at...), pathKey(f.Key)), parent, depth, opts, out)
		}
	case []any:
		for i, e := range t {
			walkNested(e, append(append(Path{}, at...), pathIdx(i)), parent, depth, opts, out)
		}
	}
}
