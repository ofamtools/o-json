package documents

import (
	"regexp"
	"strings"

	"ofam.dev/o-json/subsystems/values"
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
	mdHeadingRe = regexp.MustCompile(`(?m)^ {0,3}#{1,6}[ \t]+\S`)
	mdLinkRe    = regexp.MustCompile(`\[[^\]\n]+\]\([^)\n]+\)`)
	mdListRe    = regexp.MustCompile(`(?m)^[ \t]*(?:[-*+]|\d+[.)])[ \t]+\S`)
	mdFenceRe   = regexp.MustCompile("(?m)^[ \t]*(?:```|~~~)")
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
	if opts.Markdown && LooksLikeMarkdown(s) {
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
	v, _, err := decodeRaw(t, "json")
	if err != nil {
		return nil, false
	}
	if v.Kind() == values.ObjectKind || v.Kind() == values.ArrayKind {
		return v, true
	}
	return nil, false
}

// LooksLikeMarkdown: the string has a newline and an ATX heading, a code
// fence, a link, or at least two list lines.
func LooksLikeMarkdown(s string) bool {
	if !strings.Contains(strings.TrimSpace(s), "\n") {
		return false
	}
	if mdHeadingRe.MatchString(s) || mdFenceRe.MatchString(s) || mdLinkRe.MatchString(s) {
		return true
	}
	return len(mdListRe.FindAllStringIndex(s, 2)) >= 2
}

// NestedDoc is a detached string value found to hold JSON or Markdown.
type NestedDoc struct {
	index  int
	parent int
	depth  int
	path   values.Path
	kind   string
	text   string
	value  any
}

func (d NestedDoc) Index() int        { return d.index }
func (d NestedDoc) Parent() int       { return d.parent }
func (d NestedDoc) Depth() int        { return d.depth }
func (d NestedDoc) Path() values.Path { return d.path }
func (d NestedDoc) Kind() string      { return d.kind }
func (d NestedDoc) Text() string      { return d.text }
func (d NestedDoc) NativeValue() any  { return cloneDocValue(d.value) }

func NestedDocuments(v any, opts EmbeddedOptions) []NestedDoc {
	var out []NestedDoc
	walkNested(v, values.Path{}, -1, 1, opts, &out)
	return out
}

func walkNested(v any, at values.Path, parent, depth int, opts EmbeddedOptions, out *[]NestedDoc) {
	if depth > opts.Depth {
		return
	}
	switch t := v.(type) {
	case string:
		walkNestedString(t, at, parent, depth, opts, out)
	case values.Value:
		walkNestedValue(t, at, parent, depth, opts, out)
	case []any:
		for i, e := range t {
			index := values.NewSegment(values.SegmentInput{Kind: values.SegmentIndex, Index: i})
			walkNested(e, at.Child(index), parent, depth, opts, out)
		}
	}
}

func walkNestedValue(v values.Value, at values.Path, parent, depth int, opts EmbeddedOptions, out *[]NestedDoc) {
	switch v.Kind() {
	case values.StringKind:
		sc, _ := v.Scalar()
		walkNestedString(sc.String(), at, parent, depth, opts, out)
	case values.ObjectKind, values.ArrayKind:
		children := v.Children()
		for i := range children.ItemCount() {
			child, _ := children.At(i)
			walkNestedValue(child.Value(), at.Child(child.Segment()), parent, depth, opts, out)
		}
	}
}

func walkNestedString(text string, at values.Path, parent, depth int, opts EmbeddedOptions, out *[]NestedDoc) {
	kind, value := DetectEmbedded(text, opts)
	if kind == EmbeddedNone {
		return
	}
	if kind == EmbeddedJSON {
		text = strings.TrimSpace(text)
	}
	index := len(*out)
	*out = append(*out, NestedDoc{index: index, parent: parent, depth: depth, path: at, kind: kind, text: text, value: value})
	switch {
	case kind == EmbeddedJSON:
		walkNested(value, values.Path{}, index, depth+1, opts, out)
	case opts.Scan != nil && depth < opts.Depth:
		for _, found := range opts.Scan(text) {
			child := len(*out)
			*out = append(*out, NestedDoc{index: child, parent: index, depth: depth + 1, kind: EmbeddedJSON, value: found})
			walkNested(found, values.Path{}, child, depth+2, opts, out)
		}
	}
}

// NestedScanner is the ScanOptions.Nested func built from NestedDocuments:
// it lists the JSON and Markdown held in the strings of a top-level document,
// recursing into JSON found inside Markdown (EmbeddedOptions.Scan is wired to
// ScanDocuments). Nested JSON carries its parsed value, nested Markdown its
// text. Start and End are byte offsets in the containing string's text, with
// Line and Col locating Start; blocks found inside Markdown have their real
// offsets in that text. Lane E (the TUI list) reuses it.
func NestedScanner(eo EmbeddedOptions) func(parent RecordInput, opts ScanOptions) []RecordInput {
	return func(parent RecordInput, _ ScanOptions) []RecordInput {
		// The embedded scan runs once per Markdown string; keep its spans so
		// the blocks NestedDocuments reports can be given theirs, in order.
		found := map[string][]RecordInput{}
		eo.Scan = func(text string) []any {
			set, _ := NewExtraction(SourceText{Raw: text}, ScanOptions{Extract: ExtractAlways}).Scan()
			docs := set.records()
			var vals []any
			for _, d := range docs {
				if d.Parent < 0 {
					found[text] = append(found[text], d)
					vals = append(vals, d.Value)
				}
			}
			return vals
		}
		nested := NestedDocuments(parent.Value, eo)
		next := map[int]int{} // blocks of each Markdown parent already placed
		out := make([]RecordInput, 0, len(nested))
		for _, n := range nested {
			d := RecordInput{Parent: n.Parent(), Origin: OriginNested, Kind: n.Kind(), Value: n.NativeValue()}
			if n.Kind() == EmbeddedMarkdown {
				d.Value = n.Text()
			}
			if !n.Path().IsRoot() {
				d.Path = n.Path().String()
			}
			d.Start, d.End, d.Line, d.Col = 0, len(n.Text()), 1, 1
			if n.Path().IsRoot() && n.Parent() >= 0 {
				// a block found inside the Markdown string of its parent
				pt := nested[n.Parent()].Text()
				if blocks := found[pt]; next[n.Parent()] < len(blocks) {
					b := blocks[next[n.Parent()]]
					d.Start, d.End, d.Line, d.Col, d.Fence = b.Start, b.End, b.Line, b.Col, b.Fence
					next[n.Parent()]++
				}
			}
			out = append(out, d)
		}
		return out
	}
}
