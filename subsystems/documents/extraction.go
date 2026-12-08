package documents

import (
	"errors"
	"fmt"
	"strings"
	"unicode"
	"unicode/utf8"

	"ofam.dev/o-json/subsystems/values"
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
type RecordInput struct {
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
	Nested func(parent RecordInput, opts ScanOptions) []RecordInput
}

// SourceText locates the byte and line coordinates used during extraction.
type SourceText struct {
	Raw    string
	Format string
}

type Extraction struct {
	source SourceText
	policy ScanOptions
}

func NewExtraction(source SourceText, policy ScanOptions) Extraction {
	policy.Labels = cloneLabels(policy.Labels)
	return Extraction{source: source, policy: policy}
}

func cloneLabels(labels []string) []string {
	if labels == nil {
		return nil
	}
	return append([]string{}, labels...)
}

func (e Extraction) Scan() (DocumentSet, error) {
	parsed, err := e.scan()
	return parsed.indexed(e.source.Raw), err
}

func (e Extraction) scan() (DocumentSet, error) {
	format := normalizeFormat(e.source.Format)
	if format == "embedded" || format == "text" {
		return e.scanExplicit()
	}
	raw := e.source.Raw
	value, jsonl, err := decodeRaw(raw, e.source.Format)
	switch {
	case err == nil && jsonl:
		return DocumentSet{native: value, jsonl: true, docs: recordDocs(raw, value, e.policy)}, nil
	case err == nil:
		return DocumentSet{native: value, docs: wholeDocs(raw, value, e.policy)}, nil
	case format == "" && extractAllowed(raw, e.policy.Extract):
		if docs := scanEmbedded(raw, e.policy); len(docs) > 0 {
			return extracted(docs), nil
		}
	}
	return DocumentSet{jsonl: jsonl}, err
}

func (e Extraction) scanExplicit() (DocumentSet, error) {
	if strings.TrimSpace(e.source.Raw) == "" {
		return DocumentSet{}, errEmptyInput
	}
	docs := scanEmbedded(e.source.Raw, e.policy)
	if len(docs) == 0 {
		return DocumentSet{}, ErrNoDocuments
	}
	return extracted(docs), nil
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

func extracted(docs []RecordInput) DocumentSet {
	top := 0
	vals := make([]any, 0, len(docs))
	for _, d := range docs {
		if d.Parent < 0 {
			top++
			vals = append(vals, d.Value)
		}
	}
	var value any = vals
	if top == 1 {
		value = vals[0]
	}
	return DocumentSet{extracted: true, docs: docs, native: value}
}

// wholeDocs is the one document of a whole value.
func wholeDocs(raw string, v any, opts ScanOptions) []RecordInput {
	start := len(raw) - len(strings.TrimLeft(raw, " \t\r\n"))
	end := len(strings.TrimRight(raw, " \t\r\n"))
	if end < start {
		end = start
	}
	pos := newLinePos(raw)
	line, col := pos.at(start)
	d := RecordInput{Parent: -1, Origin: OriginWhole, Start: start, End: end, Line: line, Col: col, Value: v}
	return withNested([]RecordInput{d}, opts)
}

// recordDocs pairs each nonblank line of raw with its value in v (the array
// parseLines or parseJSONLStrict built from the same lines).
func recordDocs(raw string, v any, opts ScanOptions) []RecordInput {
	vals := arrayItems(v)
	var docs []RecordInput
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
			docs = append(docs, RecordInput{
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
func scanEmbedded(raw string, opts ScanOptions) []RecordInput {
	pos := newLinePos(raw)
	fences := fenceRanges(raw)
	var docs []RecordInput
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
		v, _, err := decodeRaw(raw[i:end], "json")
		if err != nil {
			continue
		}
		if !opts.KeepEmpty && isEmptyContainer(v) {
			i = end - 1
			continue
		}
		line, col := pos.at(i)
		docs = append(docs, RecordInput{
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

func arrayItems(v any) []any {
	switch t := v.(type) {
	case []any:
		return t
	case values.Value:
		if t.Kind() != values.ArrayKind {
			return nil
		}
		children := t.Children()
		out := make([]any, children.ItemCount())
		for i := range children.ItemCount() {
			child, _ := children.At(i)
			out[i] = child.Value()
		}
		return out
	}
	return nil
}

func isEmptyContainer(v any) bool {
	switch t := v.(type) {
	case map[string]any:
		return len(t) == 0
	case values.Value:
		return (t.Kind() == values.ObjectKind || t.Kind() == values.ArrayKind) && t.Children().Empty()
	case []any:
		return len(t) == 0
	}
	return false
}

// withNested numbers the top-level documents, labels them, and inserts each
// one's nested documents (from opts.Nested) right after it, in pre-order.
func withNested(top []RecordInput, opts ScanOptions) []RecordInput {
	out := make([]RecordInput, 0, len(top))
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
	switch t := v.(type) {
	case map[string]any:
		return DocObject
	case values.Value:
		return valueDocKind(t)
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

func valueDocKind(v values.Value) string {
	switch v.Kind() {
	case values.ObjectKind:
		return DocObject
	case values.ArrayKind:
		return DocArray
	case values.StringKind:
		return "string"
	case values.BoolKind:
		return "bool"
	case values.NullKind:
		return "null"
	default:
		return "number"
	}
}

// docLabel is the first present label field's value, else a summary.
// The fence language, when any, follows it.
func docLabel(d RecordInput, fields []string) string {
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
		return ClipLabel(t), true
	case values.Value:
		return valueLabel(t)
	case map[string]any, []any, nil:
		return "", false
	}
	return fmt.Sprint(v), true
}

func valueLabel(v values.Value) (string, bool) {
	sc, _ := v.Scalar()
	switch v.Kind() {
	case values.StringKind:
		if strings.TrimSpace(sc.String()) == "" {
			return "", false
		}
		return ClipLabel(sc.String()), true
	case values.NumberKind:
		return string(sc.Number()), true
	case values.BoolKind:
		return fmt.Sprint(sc.Bool()), true
	default:
		return "", false
	}
}

func objectGet(v any, k string) (any, bool) {
	switch t := v.(type) {
	case map[string]any:
		x, ok := t[k]
		return x, ok
	case values.Value:
		if t.Kind() == values.ObjectKind {
			return t.At(values.NewSegment(values.SegmentInput{Kind: values.SegmentKey, Key: k}))
		}
	}
	return nil, false
}

func docSummary(v any) string {
	switch t := v.(type) {
	case map[string]any:
		return Plural(len(t), "key")
	case values.Value:
		return valueSummary(t)
	case []any:
		return Plural(len(t), "item")
	case string:
		return ClipLabel(t)
	}
	return fmt.Sprint(v)
}

func valueSummary(v values.Value) string {
	sc, _ := v.Scalar()
	switch v.Kind() {
	case values.ObjectKind:
		return Plural(v.Children().ItemCount(), "key")
	case values.ArrayKind:
		return Plural(v.Children().ItemCount(), "item")
	case values.StringKind:
		return ClipLabel(sc.String())
	case values.NumberKind:
		return string(sc.Number())
	case values.BoolKind:
		return fmt.Sprint(sc.Bool())
	default:
		return "null"
	}
}

func Plural(n int, noun string) string {
	if n == 1 {
		return "1 " + noun
	}
	return fmt.Sprintf("%d %ss", n, noun)
}

func ClipLabel(s string) string {
	s = strings.Join(strings.Fields(s), " ")
	if utf8.RuneCountInString(s) <= 60 {
		return s
	}
	r := []rune(s)
	return string(r[:59]) + "…"
}
