package catalog

import (
	"encoding/json"
	"maps"

	"ofam.dev/o-json/subsystems/values"
)

// Definition is one effective record, retaining all declared properties and
// the provenance of each.
type Definition struct {
	key        values.Ref
	fields     properties
	provenance map[string]string
	source     string
}

type properties map[string]json.RawMessage

func newDefinition(key values.Ref, fields properties, source string) Definition {
	provenance := make(map[string]string, len(fields))
	for field := range fields {
		provenance[field] = source
	}
	return Definition{key: key, fields: fields, provenance: provenance, source: source}
}

// Key gives the qualified identity of this record.
func (d Definition) Key() values.Ref { return d.key }

// Source is the source of the highest-priority contribution to this record.
func (d Definition) Source() string { return d.source }

// PropertySource returns the contributing source for one property.
func (d Definition) PropertySource(name string) string { return d.provenance[name] }

// Property decodes one property into an independent Go value.
func (d Definition) Property(name string) (any, bool) {
	raw, ok := d.fields[name]
	var v any
	_ = json.Unmarshal(raw, &v)
	return v, ok
}

// Properties exposes the complete record, including identity and extra fields.
func (d Definition) Properties() map[string]any {
	out := make(map[string]any, len(d.fields))
	for name := range d.fields {
		out[name], _ = d.Property(name)
	}
	return out
}

// Decode projects the record onto the descriptor used by a consumer.
func (d Definition) Decode(dst any) error {
	raw, err := json.Marshal(d.fields)
	if err != nil {
		return err
	}
	return json.Unmarshal(raw, dst)
}

func (d Definition) MarshalJSON() ([]byte, error) { return json.Marshal(d.fields) }

func (d Definition) decodeProperty(name string, target any) error {
	if raw, ok := d.fields[name]; ok {
		return json.Unmarshal(raw, target)
	}
	return nil
}

func (d Definition) stringProperty(name string) string {
	value, _ := d.Property(name)
	result, _ := value.(string)
	return result
}

func (d Definition) merge(fields properties, source string) Definition {
	out := newDefinition(d.key, maps.Clone(d.fields), source)
	out.provenance = maps.Clone(d.provenance)
	for name, value := range fields {
		out.fields[name] = value
		out.provenance[name] = source
	}
	return out
}

// Definitions is a complete immutable registry generation.
type Definitions struct {
	entries []Definition
	index   map[values.Ref]Definition
}

func newDefinitions(entries []Definition) Definitions {
	index := make(map[values.Ref]Definition, len(entries))
	for _, d := range entries {
		index[d.Key()] = d
	}
	return Definitions{entries: entries, index: index}
}

// ByKey looks up a qualified definition.
func (d Definitions) ByKey(key values.Ref) (Definition, bool) {
	found, ok := d.index[key]
	return found, ok
}

// ByKind returns definitions in effective precedence and declaration order.
func (d Definitions) ByKind(kind string) []Definition {
	var out []Definition
	for _, row := range d.entries {
		if row.Key().Kind == kind {
			out = append(out, row)
		}
	}
	return out
}

// All returns all definitions in effective precedence and declaration order.
func (d Definitions) All() []Definition { return append([]Definition{}, d.entries...) }
