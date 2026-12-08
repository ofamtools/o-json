package catalog

import (
	"cmp"
	"encoding/json"
	"fmt"
	"slices"
	"strings"

	"ofam.dev/o-json/subsystems/values"
)

type definitionLayer struct {
	source   string
	priority int
	rows     []Definition
}

// DefinitionSet is a set of source layers and property edits to materialize.
type DefinitionSet struct {
	layers  []definitionLayer
	edits   []DefinitionChange
	editSrc string
}

func newDefinitionSet(layers []definitionLayer, edits []DefinitionChange, source string) DefinitionSet {
	return DefinitionSet{layers: layers, edits: edits, editSrc: source}
}

// Merge overlays properties by qualified identity. Higher-priority layers
// appear first in the effective registry, preserving order within a layer.
func (l definitionLayer) compare(other definitionLayer) int {
	return cmp.Or(cmp.Compare(other.priority, l.priority), strings.Compare(other.source, l.source))
}

func (l definitionLayer) definitions() []Definition { return l.rows }

func (s DefinitionSet) Merge() (Definitions, error) {
	layers := slices.Clone(s.layers)
	slices.SortStableFunc(layers, definitionLayer.compare)
	entries := mergeLayers(layers)
	for _, edit := range s.edits {
		if err := applyProperty(entries, edit, s.editSrc); err != nil {
			return Definitions{}, err
		}
	}
	return newDefinitions(entries), nil
}

// Edit returns a candidate set with an additional transaction.
func (s DefinitionSet) Edit(change DefinitionChange) DefinitionSet {
	s.edits = append(slices.Clone(s.edits), change)
	return s
}

func (s DefinitionSet) encodeEdits() ([]byte, error) {
	data, err := json.MarshalIndent(s.edits, "", "  ")
	return append(data, '\n'), err
}

func mergeLayers(layers []definitionLayer) []Definition {
	var entries []Definition
	index := map[values.Ref]int{}
	for _, layer := range layers {
		for _, row := range layer.definitions() {
			i, exists := index[row.Key()]
			if !exists {
				index[row.Key()] = len(entries)
				entries = append(entries, row)
				continue
			}
			entries[i] = row.merge(entries[i].rawProperties(), entries[i].Source()).
				withProvenance(entries[i])
		}
	}
	return entries
}

func (d Definition) rawProperties() properties { return d.fields }

func (d Definition) withProvenance(higher Definition) Definition {
	for name := range higher.fields {
		d.provenance[name] = higher.PropertySource(name)
	}
	return d
}

func applyProperty(entries []Definition, edit DefinitionChange, source string) error {
	index := slices.IndexFunc(entries, func(row Definition) bool { return row.Key() == edit.Target })
	if index < 0 {
		return fmt.Errorf("%s: unknown definition %s:%s", source, edit.Target.Kind, edit.Target.ID)
	}
	raw, err := json.Marshal(edit.Properties)
	if err != nil {
		return fmt.Errorf("%s: %w", source, err)
	}
	var fields properties
	if err := json.Unmarshal(raw, &fields); err != nil {
		return fmt.Errorf("%s: %w", source, err)
	}
	record := entries[index].merge(fields, source)
	key, err := recordIdentity(record)
	if err != nil {
		return err
	}
	if key != edit.Target && slices.ContainsFunc(entries, func(row Definition) bool { return row.Key() == key }) {
		return fmt.Errorf("%s: duplicate definition %s:%s", source, key.Kind, key.ID)
	}
	entries[index] = record.rekey(key)
	return nil
}

func (d Definition) rekey(key values.Ref) Definition {
	d.key = key
	return d
}
