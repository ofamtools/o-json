package values

import (
	"encoding/json"
	"fmt"
	"slices"
	"strconv"
	"strings"
)

// SegmentKind identifies a key, concrete array index, or array wildcard.
type SegmentKind uint8

const (
	SegmentKey SegmentKind = iota
	SegmentIndex
	SegmentWildcard
)

type SegmentInput struct {
	Kind  SegmentKind
	Key   string
	Index int
}

// Segment is one typed step. The zero segment is the empty object key.
type Segment struct {
	kind  SegmentKind
	key   string
	index int
}

func NewSegment(input SegmentInput) Segment {
	switch input.Kind {
	case SegmentIndex:
		return Segment{kind: SegmentIndex, index: input.Index}
	case SegmentWildcard:
		return Segment{kind: SegmentWildcard}
	default:
		return Segment{key: input.Key}
	}
}

func (s Segment) Kind() SegmentKind   { return s.kind }
func (s Segment) Key() (string, bool) { return s.key, s.kind == SegmentKey }
func (s Segment) Index() (int, bool)  { return s.index, s.kind == SegmentIndex }
func (s Segment) IsWildcard() bool    { return s.kind == SegmentWildcard }

func (s Segment) Text() string {
	switch s.kind {
	case SegmentIndex:
		return "[" + strconv.Itoa(s.index) + "]"
	case SegmentWildcard:
		return "[]"
	case SegmentKey:
		if isIdentifier(s.key) {
			return s.key
		}
	}
	return "[" + quoteKey(s.key) + "]"
}

func (s Segment) Wild() Segment {
	if s.kind == SegmentIndex {
		return Segment{kind: SegmentWildcard}
	}
	return s
}

// Matches accepts exact typed equality and lets a wildcard match an index.
func (s Segment) Matches(candidate Segment) bool {
	return s == candidate || (s.IsWildcard() && candidate.Kind() == SegmentIndex)
}

// Path is an immutable sequence of typed steps. Its zero value is the root.
type Path struct {
	parts []Segment
}

func ParsePath(text string) (Path, error) {
	in := strings.TrimPrefix(strings.TrimSpace(text), "$")
	var parts []Segment
	for offset := 0; offset < len(in); {
		if in[offset] == '.' {
			offset++
			if offset == len(in) && len(parts) == 0 {
				break
			}
		} else if offset > 0 && in[offset] != '[' {
			return Path{}, fmt.Errorf("path %q: expected . or [ at %d", text, offset)
		}
		part, next, err := parseSegment(in, offset)
		if err != nil {
			return Path{}, fmt.Errorf("path %q: %w", text, err)
		}
		parts = append(parts, part)
		offset = next
	}
	return Path{parts: parts}, nil
}

func parseSegment(in string, offset int) (Segment, int, error) {
	if offset < len(in) && in[offset] == '[' {
		return parseBracket(in, offset)
	}
	end := offset
	for end < len(in) && in[end] != '.' && in[end] != '[' {
		end++
	}
	if offset == end {
		return Segment{}, 0, fmt.Errorf("empty key at %d", offset)
	}
	return NewSegment(SegmentInput{Key: in[offset:end]}), end, nil
}

func parseBracket(in string, offset int) (Segment, int, error) {
	if offset+1 < len(in) && in[offset+1] == '"' {
		return parseQuotedKey(in, offset)
	}
	close := strings.IndexByte(in[offset:], ']')
	if close < 0 {
		return Segment{}, 0, fmt.Errorf("missing ] at %d", offset)
	}
	end := offset + close
	body := strings.TrimSpace(in[offset+1 : end])
	if body == "" {
		return NewSegment(SegmentInput{Kind: SegmentWildcard}), end + 1, nil
	}
	index, err := strconv.Atoi(body)
	if err != nil || index < 0 {
		return Segment{}, 0, fmt.Errorf("bad index at %d", offset)
	}
	return NewSegment(SegmentInput{Kind: SegmentIndex, Index: index}), end + 1, nil
}

func parseQuotedKey(in string, offset int) (Segment, int, error) {
	decoder := json.NewDecoder(strings.NewReader(in[offset+1:]))
	var key string
	if err := decoder.Decode(&key); err != nil {
		return Segment{}, 0, fmt.Errorf("bad quoted key at %d", offset)
	}
	end := offset + 1 + int(decoder.InputOffset())
	if end >= len(in) || in[end] != ']' {
		return Segment{}, 0, fmt.Errorf("missing ] at %d", end)
	}
	return NewSegment(SegmentInput{Key: key}), end + 1, nil
}

func (p Path) String() string {
	if p.IsRoot() {
		return "$"
	}
	var out strings.Builder
	for i, part := range p.parts {
		text := part.Text()
		switch {
		case text[0] == '[' && i == 0:
			out.WriteByte('$')
		case text[0] != '[' && i > 0:
			out.WriteByte('.')
		}
		out.WriteString(text)
	}
	return out.String()
}

func (p Path) MarshalJSON() ([]byte, error) { return json.Marshal(p.String()) }

func (p *Path) UnmarshalJSON(data []byte) error {
	var text string
	if err := json.Unmarshal(data, &text); err != nil {
		return err
	}
	parsed, err := ParsePath(text)
	if err != nil {
		return err
	}
	*p = parsed
	return nil
}

func (p Path) Depth() int            { return len(p.parts) }
func (p Path) IsRoot() bool          { return len(p.parts) == 0 }
func (p Path) Equal(other Path) bool { return slices.Equal(p.parts, other.parts) }

func (p Path) At(index int) (Segment, bool) {
	return itemAt(p.parts, index)
}

func (p Path) Child(segment Segment) Path {
	parts := make([]Segment, len(p.parts)+1)
	copy(parts, p.parts)
	parts[len(p.parts)] = segment
	return Path{parts: parts}
}

func (p Path) Parent() (Path, bool) {
	if p.IsRoot() {
		return Path{}, false
	}
	return p.Prefix(p.Depth() - 1), true
}

// Prefix returns the first depth steps, clamped to the path's bounds.
func (p Path) Prefix(depth int) Path {
	return Path{parts: p.parts[:max(0, min(depth, p.Depth()))]}
}

func (p Path) Wild() Path {
	parts := make([]Segment, p.Depth())
	for i, part := range p.parts {
		parts[i] = part.Wild()
	}
	return Path{parts: parts}
}

func (p Path) Matches(concrete Path) bool {
	if p.Depth() != concrete.Depth() {
		return false
	}
	for i, part := range p.parts {
		candidate, _ := concrete.At(i)
		if !part.Matches(candidate) {
			return false
		}
	}
	return true
}

// Lookup follows a concrete path. A present JSON null is a successful lookup.
func (p Path) Lookup(root Value) (Value, bool) {
	for _, part := range p.parts {
		child, ok := root.At(part)
		if !ok {
			return Value{}, false
		}
		root = child
	}
	return root, true
}

func (p Path) IsConcrete() bool {
	for _, part := range p.parts {
		if part.IsWildcard() {
			return false
		}
	}
	return true
}

func isIdentifier(key string) bool {
	if key == "" {
		return false
	}
	for i, r := range key {
		switch {
		case r == '_':
		case r >= 'a' && r <= 'z':
		case r >= 'A' && r <= 'Z':
		case i > 0 && r >= '0' && r <= '9':
		default:
			return false
		}
	}
	return true
}

// quoteKey uses the same escapes as the root path grammar, including DEL.
func quoteKey(key string) string {
	var out strings.Builder
	out.WriteByte('"')
	for _, r := range strings.ToValidUTF8(key, "�") {
		writeKeyRune(&out, r)
	}
	out.WriteByte('"')
	return out.String()
}

func writeKeyRune(out *strings.Builder, r rune) {
	switch r {
	case '"', '\\':
		out.WriteByte('\\')
		out.WriteRune(r)
	case '\n':
		out.WriteString(`\n`)
	case '\t':
		out.WriteString(`\t`)
	case '\r':
		out.WriteString(`\r`)
	case '\b':
		out.WriteString(`\b`)
	case '\f':
		out.WriteString(`\f`)
	default:
		if r < 0x20 || r == 0x7f {
			fmt.Fprintf(out, `\u%04x`, r)
		} else {
			out.WriteRune(r)
		}
	}
}
