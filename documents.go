package main

import (
	"errors"
	"fmt"
	"sort"
	"strings"
	"unicode"
	"unicode/utf8"
)

// Document kinds. Top-level documents are object, array or a scalar type;
// markdown and json are strings detected inside a parent (nested scan).
const (
	DocObject   = "object"
	DocArray    = "array"
	DocMarkdown = "markdown"
	DocJSON     = "json"
)

// Document origins: how a document was found in its parent's text.
const (
	OriginWhole    = "whole"    // the input is one value
	OriginRecord   = "record"   // one JSONL line
	OriginEmbedded = "embedded" // found inside arbitrary text
	OriginNested   = "nested"   // inside a string value of its parent
)

// Extract modes for ScanOptions.Extract (the input.extract setting).
const (
	ExtractAuto   = "auto"   // fall back to the embedded scan when the text does not start with { or [
	ExtractAlways = "always" // fall back even when it does
	ExtractOff    = "off"    // never: keep the parse error
)

// ErrNoDocuments is the embedded scan's error when text holds no JSON object
// or array.
var ErrNoDocuments = errors.New("no JSON object or array found in the text")

// DefaultDocLabels are the fields a document's label comes from, first
// present wins (the documents.label setting's default).
var DefaultDocLabels = []string{"title", "name", "id", "kind", "type"}

// Document is one value found in the input. Start and End are the byte span
// in the parent's text (the input for top-level documents); Line and Col
// (1-based, Col in runes) locate Start.
type Document struct {
	Index  int    `json:"index"`
	Parent int    `json:"parent"`
	Kind   string `json:"kind"`
	Origin string `json:"origin"`
	Start  int    `json:"start"`
	End    int    `json:"end"`
	Line   int    `json:"line"`
	Col    int    `json:"col"`
	Path   string `json:"path,omitempty"`  // nested documents: the string's path in the parent
	Fence  string `json:"fence,omitempty"` // the language of the ``` fence holding it, if any
	Label  string `json:"label"`
	Value  any    `json:"value,omitempty"`
}

// ScanOptions tune ScanDocuments. The zero value is the default.
type ScanOptions struct {
	Extract   string   // ExtractAuto ("" too), ExtractAlways or ExtractOff
	KeepEmpty bool     // keep {} and [] found in text (documents.skipEmpty off)
	Labels    []string // label fields; nil means DefaultDocLabels
	// Nested, when set, returns the nested documents of a top-level one
	// (their Parent, Index and Origin are set by the scanner). It is the
	// seam for the nested-string walker; nil scans no nested documents.
	Nested func(parent Document, opts ScanOptions) []Document
}

// Parsed is one input read into a value and its documents.
type Parsed struct {
	Value     any
	JSONL     bool // the text holds one value per line
	Extracted bool // the documents were found inside text
	Docs      []Document
}

// ParseInput decodes raw in format ("" = auto JSON, JSONL, then the embedded
// scan as opts.Extract allows) and lists its documents. One document is the
// value; several are an array of their values, as JSONL is.
func ParseInput(raw, format string, opts ScanOptions) (Parsed, error) {
	f := NormalizeFormat(format)
	switch f {
	case "":
		v, err := ParseJSON(raw)
		if err == nil {
			return Parsed{Value: v, Docs: wholeDocs(raw, v, opts)}, nil
		}
		if errors.Is(err, ErrEmpty) {
			return Parsed{}, err
		}
		w, derr := ParseDocument(raw)
		if derr == nil {
			return Parsed{Value: w, JSONL: true, Docs: recordDocs(raw, w, opts)}, nil
		}
		if errOffset(derr, raw) > errOffset(err, raw) {
			err = derr
		}
		if extractAllowed(raw, opts.Extract) {
			if docs := scanEmbedded(raw, opts); len(docs) > 0 {
				return extracted(docs, opts), nil
			}
		}
		return Parsed{}, err
	case "embedded", "text":
		if strings.TrimSpace(raw) == "" {
			return Parsed{}, ErrEmpty
		}
		docs := scanEmbedded(raw, opts)
		if len(docs) == 0 {
			return Parsed{}, ErrNoDocuments
		}
		return extracted(docs, opts), nil
	case "jsonl":
		v, err := parseJSONLStrict(raw)
		if err != nil {
			return Parsed{JSONL: true}, err
		}
		return Parsed{Value: v, JSONL: true, Docs: recordDocs(raw, v, opts)}, nil
	}
	v, err := parseOther(raw, f, format)
	if err != nil {
		return Parsed{}, err
	}
	return Parsed{Value: v, Docs: wholeDocs(raw, v, opts)}, nil
}

// ScanDocuments lists the documents in raw read with the auto format.
func ScanDocuments(raw string, opts ScanOptions) ([]Document, error) {
	p, err := ParseInput(raw, "", opts)
	return p.Docs, err
}

func extractAllowed(raw, mode string) bool {
	switch mode {
	case ExtractOff:
		return false
	case ExtractAlways:
		return true
	}
	t := strings.TrimSpace(raw)
	return t != "" && t[0] != '{' && t[0] != '['
}

func extracted(docs []Document, opts ScanOptions) Parsed {
	top := 0
	vals := make([]any, 0, len(docs))
	for _, d := range docs {
		if d.Parent < 0 {
			top++
			vals = append(vals, d.Value)
		}
	}
	p := Parsed{Extracted: true, Docs: docs, Value: vals}
	if top == 1 {
		p.Value = vals[0]
	}
	return p
}

// wholeDocs is the one document of a whole value.
func wholeDocs(raw string, v any, opts ScanOptions) []Document {
	start := len(raw) - len(strings.TrimLeft(raw, " \t\r\n"))
	end := len(strings.TrimRight(raw, " \t\r\n"))
	if end < start {
		end = start
	}
	pos := newLinePos(raw)
	line, col := pos.at(start)
	d := Document{Parent: -1, Origin: OriginWhole, Start: start, End: end, Line: line, Col: col, Value: v}
	return withNested([]Document{d}, opts)
}

// recordDocs pairs each nonblank line of raw with its value in v (the array
// parseLines or parseJSONLStrict built from the same lines).
func recordDocs(raw string, v any, opts ScanOptions) []Document {
	vals, _ := v.([]any)
	var docs []Document
	line := 1
	for start := 0; start < len(raw) && len(docs) < len(vals); line++ {
		end := strings.IndexByte(raw[start:], '\n')
		next := len(raw)
		if end >= 0 {
			end += start
			next = end + 1
		} else {
			end = len(raw)
		}
		text := raw[start:end]
		if trimmed := strings.TrimSpace(text); trimmed != "" {
			lead := len(text) - len(strings.TrimLeft(text, " \t\r"))
			s := start + lead
			docs = append(docs, Document{
				Parent: -1, Origin: OriginRecord,
				Start: s, End: s + len(trimmed),
				Line: line, Col: utf8.RuneCountInString(text[:lead]) + 1,
				Value: vals[len(docs)],
			})
		}
		start = next
	}
	return withNested(docs, opts)
}

// scanEmbedded finds every JSON object and array in raw. At each { or [
// outside a found document, a bracket match that skips strings gives the
// candidate end; the candidate counts when it decodes. A candidate that does
// not decode is skipped one byte, so a document inside it can still be found.
// Logic adapted from tuios internal/scrollback ExtractJSON (byte offsets,
// spans kept).
func scanEmbedded(raw string, opts ScanOptions) []Document {
	pos := newLinePos(raw)
	fences := fenceRanges(raw)
	var docs []Document
	for i := 0; i < len(raw); i++ {
		c := raw[i]
		if c != '{' && c != '[' {
			continue
		}
		if attachedToPrev(raw, i) {
			continue
		}
		end := matchBracket(raw, i)
		if end < 0 {
			continue
		}
		v, err := ParseJSON(raw[i:end])
		if err != nil {
			continue
		}
		if !opts.KeepEmpty && isEmptyContainer(v) {
			i = end - 1
			continue
		}
		line, col := pos.at(i)
		docs = append(docs, Document{
			Parent: -1, Origin: OriginEmbedded,
			Start: i, End: end, Line: line, Col: col,
			Fence: fences.lang(i), Value: v,
		})
		i = end - 1
	}
	return withNested(docs, opts)
}

// attachedToPrev reports whether the bracket at raw[i] directly follows an
// identifier character (letter, digit, _) or a closing ) or ]. That makes it
// an index, call or label suffix (arr["k"], list[0], A["label"]), not the
// start of a standalone JSON value.
func attachedToPrev(raw string, i int) bool {
	r, _ := utf8.DecodeLastRuneInString(raw[:i])
	return r == ')' || r == ']' || r == '_' || unicode.IsLetter(r) || unicode.IsDigit(r)
}

// matchBracket returns the end (exclusive) of the bracket opened at raw[i],
// skipping strings, or -1 when it never closes.
func matchBracket(raw string, i int) int {
	open := raw[i]
	close := byte('}')
	if open == '[' {
		close = ']'
	}
	depth := 0
	inStr, esc := false, false
	for j := i; j < len(raw); j++ {
		ch := raw[j]
		switch {
		case esc:
			esc = false
		case inStr && ch == '\\':
			esc = true
		case ch == '"':
			inStr = !inStr
		case inStr:
		case ch == open:
			depth++
		case ch == close:
			depth--
			if depth == 0 {
				return j + 1
			}
		}
	}
	return -1
}

func isEmptyContainer(v any) bool {
	switch t := v.(type) {
	case map[string]any:
		return len(t) == 0
	case Object:
		return len(t) == 0
	case []any:
		return len(t) == 0
	}
	return false
}

// withNested numbers the top-level documents, labels them, and inserts each
// one's nested documents (from opts.Nested) right after it, in pre-order.
func withNested(top []Document, opts ScanOptions) []Document {
	out := make([]Document, 0, len(top))
	for _, d := range top {
		d.Index, d.Parent = len(out), -1
		d.Kind = docKind(d.Value)
		d.Label = docLabel(d, opts.Labels)
		out = append(out, d)
		if opts.Nested == nil {
			continue
		}
		parent := d.Index
		base := len(out)
		for _, n := range opts.Nested(d, opts) {
			n.Index = len(out)
			if n.Parent < 0 {
				n.Parent = parent
			} else {
				n.Parent += base // child indices are relative to the walker's list
			}
			if n.Origin == "" {
				n.Origin = OriginNested
			}
			if n.Label == "" {
				n.Label = docLabel(n, opts.Labels)
			}
			out = append(out, n)
		}
	}
	return out
}

func docKind(v any) string {
	switch v.(type) {
	case map[string]any, Object:
		return DocObject
	case []any:
		return DocArray
	case string:
		return "string"
	case bool:
		return "bool"
	case nil:
		return "null"
	}
	return "number"
}

// docLabel is the first present label field's value, else a summary.
// The fence language, when any, follows it.
func docLabel(d Document, fields []string) string {
	if fields == nil {
		fields = DefaultDocLabels
	}
	label := ""
	if d.Kind == DocObject {
		for _, f := range fields {
			if s, ok := labelField(d.Value, f); ok {
				label = s
				break
			}
		}
	}
	if label == "" {
		label = docSummary(d.Value)
	}
	if d.Fence != "" {
		label += " · ```" + d.Fence
	}
	return label
}

// labelField reads a dotted path of object keys and formats a scalar there.
func labelField(v any, path string) (string, bool) {
	for _, k := range strings.Split(path, ".") {
		next, ok := objectGet(v, k)
		if !ok {
			return "", false
		}
		v = next
	}
	switch t := v.(type) {
	case string:
		if strings.TrimSpace(t) == "" {
			return "", false
		}
		return clipLabel(t), true
	case map[string]any, Object, []any, nil:
		return "", false
	}
	return fmt.Sprint(v), true
}

func objectGet(v any, k string) (any, bool) {
	switch t := v.(type) {
	case map[string]any:
		x, ok := t[k]
		return x, ok
	case Object:
		return t.Get(k)
	}
	return nil, false
}

func docSummary(v any) string {
	switch t := v.(type) {
	case map[string]any:
		return plural(len(t), "key")
	case Object:
		return plural(len(t), "key")
	case []any:
		return plural(len(t), "item")
	case string:
		return clipLabel(t)
	}
	return fmt.Sprint(v)
}

func plural(n int, noun string) string {
	if n == 1 {
		return "1 " + noun
	}
	return fmt.Sprintf("%d %ss", n, noun)
}

func clipLabel(s string) string {
	s = strings.Join(strings.Fields(s), " ")
	if utf8.RuneCountInString(s) <= 60 {
		return s
	}
	r := []rune(s)
	return string(r[:59]) + "…"
}

// linePos turns byte offsets into 1-based line and rune column.
type linePos struct {
	raw   string
	lines []int // offset of each line start
}

func newLinePos(raw string) linePos {
	lp := linePos{raw: raw, lines: []int{0}}
	for i := 0; i < len(raw); i++ {
		if raw[i] == '\n' {
			lp.lines = append(lp.lines, i+1)
		}
	}
	return lp
}

func (lp linePos) at(off int) (line, col int) {
	n := sort.Search(len(lp.lines), func(i int) bool { return lp.lines[i] > off })
	start := lp.lines[n-1]
	return n, utf8.RuneCountInString(lp.raw[start:off]) + 1
}

// fenceSpans are the content spans of ``` (or ~~~) fenced blocks and their
// languages.
type fenceSpans []struct {
	start, end int
	lang       string
}

func fenceRanges(raw string) fenceSpans {
	var out fenceSpans
	open, marker, lang := -1, "", ""
	for start := 0; start < len(raw); {
		end := strings.IndexByte(raw[start:], '\n')
		next := len(raw)
		if end >= 0 {
			end += start
			next = end + 1
		} else {
			end = len(raw)
		}
		line := strings.TrimRight(raw[start:end], "\r")
		t := strings.TrimLeft(line, " ")
		if len(line)-len(t) <= 3 {
			switch {
			case open < 0 && (strings.HasPrefix(t, "```") || strings.HasPrefix(t, "~~~")):
				marker = t[:3]
				open = next
				lang = strings.TrimSpace(strings.TrimLeft(t, marker[:1]))
				if f := strings.Fields(lang); len(f) > 0 {
					lang = f[0]
				}
			case open >= 0 && strings.HasPrefix(t, marker) && strings.TrimSpace(strings.TrimLeft(t, marker[:1])) == "":
				out = append(out, struct {
					start, end int
					lang       string
				}{open, start, lang})
				open = -1
			}
		}
		start = next
	}
	return out
}

// lang is the language of the fence holding off ("" when none, or when the
// fence names no language).
func (fs fenceSpans) lang(off int) string {
	for _, f := range fs {
		if off >= f.start && off < f.end {
			return f.lang
		}
	}
	return ""
}
