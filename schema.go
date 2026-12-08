package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"sort"
	"strconv"
	"strings"

	"ofam.dev/o-json/subsystems/formats"
)

// Field is one key and value of an ordered JSON object.
type Field struct {
	Key   string
	Value any
}

// Object is a JSON object that keeps its key order. Duplicate keys in the
// source keep the first position and the last value, as jq does.
type Object []Field

// MarshalJSON writes the object in key order.
func (o Object) MarshalJSON() ([]byte, error) { return FormatJSON(o, false) }

// Get returns the value of key.
func (o Object) Get(key string) (any, bool) {
	for _, f := range o {
		if f.Key == key {
			return f.Value, true
		}
	}
	return nil, false
}

// set returns a copy of o with key set, appended when new.
func (o Object) set(key string, v any) Object {
	out := make(Object, len(o), len(o)+1)
	copy(out, o)
	for i := range out {
		if out[i].Key == key {
			out[i].Value = v
			return out
		}
	}
	return append(out, Field{key, v})
}

// ErrEmpty reports a document with no JSON value in it.
var ErrEmpty = formats.ErrEmpty

// ParseError is the legacy source-coordinate shape used by root callers.
type ParseError struct {
	Offset, Line, Col int
	Msg               string
}

func (e *ParseError) Error() string {
	return fmt.Sprintf("invalid JSON at line %d, col %d: %s", e.Line, e.Col, e.Msg)
}

func legacyFormatError(err error) error {
	var syntax *formats.ParseError
	if errors.As(err, &syntax) {
		return &ParseError{Offset: syntax.Offset(), Line: syntax.Line(), Col: syntax.Column(), Msg: syntax.Message()}
	}
	return err
}

func ParseValues(raw string) ([]any, error) {
	values, err := formats.ParseValues(raw)
	for i, value := range values {
		values[i] = fromFormatValue(value)
	}
	return values, legacyFormatError(err)
}

func ParseJSON(raw string) (any, error) {
	value, err := formats.ParseJSON(raw)
	return fromFormatValue(value), legacyFormatError(err)
}

func ParseDocument(raw string) (any, error) {
	value, err := formats.ParseDocument(raw)
	return fromFormatValue(value), legacyFormatError(err)
}

func FormatJSON(value any, pretty bool) ([]byte, error) {
	return formats.FormatJSON(toFormatValue(value), pretty)
}

// Lookup returns the value of key when v is an object holding it.
func Lookup(v any, key string) (any, bool) {
	if o, ok := v.(Object); ok {
		return o.Get(key)
	}
	return nil, false
}

// PathPart is one step of a Path: a key, a wildcard array step (Array) or a
// concrete array step (Indexed with Index).
type PathPart struct {
	Key     string
	Array   bool
	Index   int
	Indexed bool
}

// Path addresses values in a document. The empty path is the whole document.
type Path []PathPart

// MarshalJSON encodes p as its canonical path string (e.g. "orders[].id").
func (p Path) MarshalJSON() ([]byte, error) {
	return json.Marshal(p.String())
}

// UnmarshalJSON decodes p from a canonical path string.
func (p *Path) UnmarshalJSON(data []byte) error {
	var s string
	if err := json.Unmarshal(data, &s); err != nil {
		return err
	}
	parsed, err := ParsePath(s)
	if err != nil {
		return err
	}
	*p = parsed
	return nil
}

func isIdent(k string) bool {
	if k == "" {
		return false
	}
	for i, r := range k {
		if !(r == '_' || r >= 'a' && r <= 'z' || r >= 'A' && r <= 'Z' || i > 0 && r >= '0' && r <= '9') {
			return false
		}
	}
	return true
}

func quoteKey(key string) string { return formats.QuoteString(key) }

// String is the canonical form: "$" for the root, "orders[].id",
// "$[].name", `meta["a b"]`, "items[2]".
func (p Path) String() string {
	if len(p) == 0 {
		return "$"
	}
	var b strings.Builder
	for i, s := range p {
		switch {
		case s.Array:
			b.WriteString("[]")
		case s.Indexed:
			fmt.Fprintf(&b, "[%d]", s.Index)
		case isIdent(s.Key):
			if i > 0 {
				b.WriteByte('.')
			}
			b.WriteString(s.Key)
		default:
			b.WriteString("[" + quoteKey(s.Key) + "]")
		}
	}
	out := b.String()
	if out[0] == '[' {
		out = "$" + out
	}
	return out
}

// Child returns p extended by one step, without sharing p's storage.
func (p Path) Child(s PathPart) Path {
	return append(append(Path{}, p...), s)
}

// Wild returns p with concrete indexes turned into wildcards.
func (p Path) Wild() Path {
	out := append(Path{}, p...)
	for i := range out {
		if out[i].Indexed {
			out[i] = PathPart{Array: true}
		}
	}
	return out
}

// HasPrefix reports whether q is a prefix of p.
func (p Path) HasPrefix(q Path) bool {
	return len(q) <= len(p) && p[:len(q)].String() == q.String()
}

// ParsePath reads the canonical form. A leading "$" or "." is optional, and
// bracketed keys take JSON string syntax.
func ParsePath(s string) (Path, error) {
	in := strings.TrimPrefix(strings.TrimSpace(s), "$")
	bad := func(i int, msg string) (Path, error) {
		return nil, fmt.Errorf("path %q: %s at %d", s, msg, i)
	}
	p := Path{}
	for i := 0; i < len(in); {
		switch {
		case in[i] == '[':
			if i+1 < len(in) && in[i+1] == '"' {
				dec := json.NewDecoder(strings.NewReader(in[i+1:]))
				var k string
				if err := dec.Decode(&k); err != nil {
					return bad(i, "bad quoted key")
				}
				j := i + 1 + int(dec.InputOffset())
				if j >= len(in) || in[j] != ']' {
					return bad(j, "missing ]")
				}
				p, i = append(p, PathPart{Key: k}), j+1
				continue
			}
			end := strings.IndexByte(in[i:], ']')
			if end < 0 {
				return bad(i, "missing ]")
			}
			body := strings.TrimSpace(in[i+1 : i+end])
			if n, err := strconv.Atoi(body); err == nil && n >= 0 {
				p = append(p, PathPart{Index: n, Indexed: true})
			} else if body == "" {
				p = append(p, PathPart{Array: true})
			} else {
				return bad(i, "bad index")
			}
			i += end + 1
			continue
		case in[i] == '.':
			i++
			if i == len(in) && len(p) == 0 {
				return p, nil
			}
			if i < len(in) && in[i] == '[' {
				continue
			}
		case i > 0:
			return bad(i, "expected . or [")
		}
		j := i
		for j < len(in) && in[j] != '.' && in[j] != '[' {
			j++
		}
		if j == i {
			return bad(i, "empty key")
		}
		p, i = append(p, PathPart{Key: in[i:j]}), j
	}
	return p, nil
}

// MustPath parses a path and panics on error (tests and literals).
func MustPath(s string) Path {
	p, err := ParsePath(s)
	if err != nil {
		panic(err)
	}
	return p
}

// step follows one non-wildcard part.
func step(v any, s PathPart) (any, bool) {
	if s.Indexed {
		if a, ok := v.([]any); ok && s.Index >= 0 && s.Index < len(a) {
			return a[s.Index], true
		}
		return nil, false
	}
	return Lookup(v, s.Key)
}

// AtPath returns the value at p. A wildcard step takes the first element
// for which the rest of the path exists.
func AtPath(v any, p Path) (any, bool) {
	if len(p) == 0 {
		return v, true
	}
	if p[0].Array {
		a, _ := v.([]any)
		for _, e := range a {
			if r, ok := AtPath(e, p[1:]); ok {
				return r, true
			}
		}
		return nil, false
	}
	next, ok := step(v, p[0])
	if !ok {
		return nil, false
	}
	return AtPath(next, p[1:])
}

// ReplaceAt returns a copy of v with the value at p replaced. A wildcard step
// picks the same element AtPath picks. A missing last key of an object is
// added. The input is not modified.
func ReplaceAt(v any, p Path, repl any) (any, error) {
	if len(p) == 0 {
		return repl, nil
	}
	s := p[0]
	switch t := v.(type) {
	case []any:
		i := s.Index
		if s.Array {
			i = -1
			for j, e := range t {
				if _, ok := AtPath(e, p[1:]); ok {
					i = j
					break
				}
			}
		}
		if (s.Array || s.Indexed) && i >= 0 && i < len(t) {
			e, err := ReplaceAt(t[i], p[1:], repl)
			if err != nil {
				return nil, err
			}
			out := append([]any{}, t...)
			out[i] = e
			return out, nil
		}
	case Object:
		if !s.Array && !s.Indexed {
			cur, ok := t.Get(s.Key)
			if ok || len(p) == 1 {
				e, err := ReplaceAt(cur, p[1:], repl)
				if err != nil {
					return nil, err
				}
				return t.set(s.Key, e), nil
			}
		}
	}
	return nil, fmt.Errorf("path %s not found", p)
}

// Schema is the merged shape of every value at one path. For a key child,
// Count is the number of parent objects holding the key and Total the number
// of values observed at the parent node (scalars and nulls included when the
// parent is mixed). For an element child ("[]"), Count is the number of
// elements and Total the number of arrays.
type Schema struct {
	Name     string
	Path     Path
	Type     string // object, array, string, number, bool, null or mixed
	Types    map[string]int
	Count    int
	Total    int
	Sample   any
	Children []*Schema

	objs, arrs int
	keys       map[string]*Schema
	elem       *Schema
}

// InferSchema merges the shapes of all array elements in v.
func InferSchema(v any) *Schema {
	s := &Schema{Name: "$", Path: Path{}, Total: 1}
	s.add(v)
	s.finish()
	return s
}

func typeName(v any) string {
	switch v.(type) {
	case nil:
		return "null"
	case bool:
		return "bool"
	case string:
		return "string"
	case Object:
		return "object"
	case []any:
		return "array"
	}
	return "number"
}

func (s *Schema) add(v any) {
	s.Count++
	if s.Types == nil {
		s.Types = map[string]int{}
	}
	tn := typeName(v)
	s.Types[tn]++
	switch t := v.(type) {
	case Object:
		s.objs++
		for _, f := range t {
			c := s.keys[f.Key]
			if c == nil {
				if s.keys == nil {
					s.keys = map[string]*Schema{}
				}
				c = &Schema{Name: f.Key, Path: s.Path.Child(PathPart{Key: f.Key})}
				s.keys[f.Key] = c
				s.Children = append(s.Children, c)
			}
			c.add(f.Value)
		}
	case []any:
		s.arrs++
		if s.elem == nil {
			s.elem = &Schema{Name: "[]", Path: s.Path.Child(PathPart{Array: true})}
			s.Children = append(s.Children, s.elem)
		}
		for _, e := range t {
			s.elem.add(e)
		}
	default:
		if s.Sample == nil {
			s.Sample = v
		}
	}
}

func (s *Schema) finish() {
	// "empty" is a shape never observed (the element of empty arrays),
	// distinct from an observed null.
	s.Type = "empty"
	switch len(s.Types) {
	case 0:
	case 1:
		for t := range s.Types {
			s.Type = t
		}
	default:
		s.Type = "mixed"
	}
	for _, c := range s.Children {
		c.Total = s.Count
		if c == s.elem {
			c.Total = s.arrs
		}
		c.finish()
	}
}

// Find returns the schema node for p; concrete indexes match the element node.
func (s *Schema) Find(p Path) *Schema {
	for _, part := range p {
		if s == nil {
			return nil
		}
		if part.Array || part.Indexed {
			s = s.elem
		} else {
			s = s.keys[part.Key]
		}
	}
	return s
}

// Walk visits s and its descendants depth first.
func (s *Schema) Walk(fn func(*Schema)) {
	fn(s)
	for _, c := range s.Children {
		c.Walk(fn)
	}
}

// ExpandPaths turns each path into the leaf paths under it in v: objects
// become their fields, arrays their elements, and an array with no elements
// its wildcard (rows with empty cells). Paths not in v stay as they are. No paths means the root.
func ExpandPaths(v any, paths []Path) []Path {
	if len(paths) == 0 {
		paths = []Path{{}}
	}
	s := InferSchema(v)
	var out []Path
	seen := map[string]bool{}
	add := func(p Path) {
		if k := p.String(); !seen[k] {
			seen[k] = true
			out = append(out, p)
		}
	}
	var leaves func(n *Schema, p Path)
	leaves = func(n *Schema, p Path) {
		if len(n.Children) == 0 {
			add(p)
			return
		}
		for _, c := range n.Children {
			part := PathPart{Key: c.Name}
			if c == n.elem {
				part = PathPart{Array: true}
			}
			leaves(c, p.Child(part))
		}
	}
	for _, p := range paths {
		if n := s.Find(p); n != nil {
			leaves(n, append(Path{}, p...))
		} else {
			add(p)
		}
	}
	return out
}

// schemaOrder ranks paths by their first appearance in the document.
func schemaOrder(v any, paths []Path) []Path {
	rank := map[string]int{}
	InferSchema(v).Walk(func(n *Schema) { rank[n.Path.String()] = len(rank) })
	out := append([]Path{}, paths...)
	sort.SliceStable(out, func(i, j int) bool {
		ri, ok1 := rank[out[i].Wild().String()]
		rj, ok2 := rank[out[j].Wild().String()]
		return ok1 && (!ok2 || ri < rj)
	})
	return out
}
