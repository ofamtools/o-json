package readers

import (
	"slices"
	"strings"

	"ofam.dev/o-json/subsystems/values"
)

// Profile compiles the paths shared by matching and extraction.
type Profile struct {
	definition Definition
	selectors  map[string]selector
	encode     func(values.Value) ([]byte, error)
}

func NewProfile(definition Definition, encode func(values.Value) ([]byte, error)) Profile {
	p := Profile{definition: definition, encode: encode, selectors: make(map[string]selector)}
	for _, adapter := range definition.Adapters {
		p.compileRules(adapter.Match)
		p.compileExtract(adapter.Extract)
		for _, rule := range adapter.Emit {
			p.compile(rule.ForEach)
			p.compileRules(rule.Match)
			p.compileExtract(rule.Extract)
		}
	}
	return p
}

func (p Profile) compileRules(rules []ReaderMatchRule) {
	for _, rule := range rules {
		p.compile(rule.Path)
	}
}

func (p Profile) compileExtract(extract map[string][]string) {
	for _, paths := range extract {
		for _, path := range paths {
			p.compile(path)
		}
	}
}

func (p Profile) compile(expr string) {
	if _, compiled := p.selectors[expr]; !compiled {
		p.selectors[expr] = parseSelector(expr)
	}
}

func (p Profile) Match(record values.Value) bool {
	_, ok := p.matchingAdapter(record)
	return ok
}

func (p Profile) matchingAdapter(record values.Value) (ReaderAdapter, bool) {
	for _, ad := range p.definition.Adapters {
		if p.matchRules(record, values.Value{}, ad.Match) {
			return ad, true
		}
	}
	return ReaderAdapter{}, false
}

// Read returns the first entry emitted by the first matching adapter.
func (p Profile) Read(record values.Value) (Entry, bool) {
	entries := p.read(record, 0, values.Location{})
	if len(entries) == 0 {
		return Entry{}, false
	}
	return newEntry(entries[0]), true
}

func (p Profile) read(record values.Value, index int, source values.Location) []EntryData {
	ad, ok := p.matchingAdapter(record)
	if !ok {
		return nil
	}
	rules := ad.Emit
	if len(rules) == 0 && len(ad.Extract) > 0 {
		rules = []ReaderEmitRule{{Extract: ad.Extract}}
	}
	var out []EntryData
	for i := 0; i < len(rules); {
		rule := rules[i]
		if rule.ForEach == "" {
			if entry, ok := p.emit(record, values.Value{}, EntryData{SourceIndex: index, Adapter: ad.Name, Source: source}, rule); ok {
				out = append(out, entry)
			}
			i++
			continue
		}
		// Group consecutive rules with one path to preserve block order.
		j := i + 1
		for j < len(rules) && rules[j].ForEach == rule.ForEach {
			j++
		}
		out = p.emitGroup(out, record, EntryData{SourceIndex: index, Adapter: ad.Name, Source: source}, rules[i:j])
		i = j
	}
	return out
}

func (p Profile) emitGroup(out []EntryData, record values.Value, initial EntryData, group []ReaderEmitRule) []EntryData {
	// ForEach accepts a document path, while extract selectors also accept literals and parents.
	path, err := values.ParsePath(group[0].ForEach)
	if err != nil {
		return out
	}
	target, ok := path.FirstAt(record)
	if !ok || target.Kind() != values.ArrayKind {
		return out
	}
	for _, elem := range elements(target) {
		for _, rule := range group {
			if p.matchRules(elem, record, rule.Match) {
				if entry, ok := p.extract(elem, record, initial, rule); ok {
					out = append(out, entry)
				}
				break
			}
		}
	}
	return out
}

func (p Profile) emit(cur, parent values.Value, initial EntryData, rule ReaderEmitRule) (EntryData, bool) {
	if !p.matchRules(cur, parent, rule.Match) {
		return EntryData{}, false
	}
	return p.extract(cur, parent, initial, rule)
}

func (p Profile) matchRules(cur, parent values.Value, rules []ReaderMatchRule) bool {
	for _, rule := range rules {
		val, exists := p.selectors[rule.Path].resolve(cur, parent)
		if !matches(val, exists, rule) {
			return false
		}
	}
	return true
}

func matches(val values.Value, exists bool, rule ReaderMatchRule) bool {
	if rule.Exists != nil && exists != *rule.Exists {
		return false
	}
	if rule.IsArray != nil && (val.Kind() == values.ArrayKind) != *rule.IsArray {
		return false
	}
	return matchesText(scalarString(val), exists, rule)
}

func matchesText(text string, exists bool, rule ReaderMatchRule) bool {
	if rule.Equals != "" && (!exists || text != rule.Equals) {
		return false
	}
	if len(rule.In) > 0 && (!exists || !slices.Contains(rule.In, text)) {
		return false
	}
	return rule.Prefix == "" || exists && strings.HasPrefix(text, rule.Prefix)
}

type selector struct {
	path    values.Path
	literal string
	kind    selectorKind
}

type selectorKind uint8

const (
	invalidSelector selectorKind = iota
	recordSelector
	parentSelector
	literalSelector
)

func parseSelector(expr string) selector {
	if literal, ok := strings.CutPrefix(expr, "="); ok {
		return selector{kind: literalSelector, literal: literal}
	}
	kind := recordSelector
	if rest, ok := strings.CutPrefix(expr, "$parent."); ok {
		expr, kind = rest, parentSelector
	}
	path, err := values.ParsePath(expr)
	if err != nil {
		return selector{}
	}
	return selector{kind: kind, path: path}
}

func (s selector) resolve(cur, parent values.Value) (values.Value, bool) {
	switch s.kind {
	case recordSelector:
		return s.path.FirstAt(cur)
	case parentSelector:
		if parent.Kind() != values.NullKind {
			return s.path.FirstAt(parent)
		}
	case literalSelector:
		return values.NewValue(values.ValueInput{Kind: values.StringKind, Scalar: values.NewScalar(values.ScalarInput{String: s.literal})}), true
	}
	return values.Value{}, false
}
