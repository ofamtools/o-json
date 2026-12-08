package catalog

import (
	"encoding/json"
	"fmt"
	"path/filepath"
	"slices"
	"strings"

	"ofam.dev/o-json/subsystems/values"
	"ofam.dev/ochazuke/config"
)

func decodeLayer(layer DefinitionLayer, convention string) (definitionLayer, error) {
	rows, err := decodeRows(config.StripJSONC(layer.Data), layer.Source, convention)
	if err != nil {
		return definitionLayer{}, fmt.Errorf("%s: %w", layer.Source, err)
	}
	seen := map[values.Ref]bool{}
	result := make([]Definition, 0, len(rows))
	for i, properties := range rows {
		row := newDefinition(values.Ref{}, properties, layer.Source)
		key, err := recordIdentity(row)
		if err != nil {
			return definitionLayer{}, fmt.Errorf("row %d: %w", i+1, err)
		}
		if seen[key] {
			return definitionLayer{}, fmt.Errorf("%s row %d: duplicate definition %s:%s", layer.Source, i+1, key.Kind, key.ID)
		}
		seen[key] = true
		result = append(result, row.rekey(key))
	}
	return definitionLayer{source: layer.Source, priority: layer.Priority, rows: result}, nil
}

func recordIdentity(record Definition) (values.Ref, error) {
	key := values.Ref{Kind: record.stringProperty("kind"), ID: record.stringProperty("id")}
	if strings.TrimSpace(key.Kind) == "" || strings.TrimSpace(key.ID) == "" {
		return values.Ref{}, fmt.Errorf("%s: definition needs a string kind and id", record.Source())
	}
	return key, nil
}

func decodeRows(data []byte, source, convention string) ([]properties, error) {
	var list []properties
	if err := json.Unmarshal(data, &list); err == nil && list != nil {
		if convention == "bindings" {
			normalizeBindings(list)
		}
		return list, nil
	}
	var record properties
	if err := json.Unmarshal(data, &record); err != nil {
		return nil, err
	}
	if record == nil {
		return nil, fmt.Errorf("expected a definition object or array")
	}
	if isDefinition(record) {
		return []properties{record}, nil
	}
	return normalizeObject(record, source, convention)
}

func isDefinition(record properties) bool {
	return record["kind"] != nil && record["id"] != nil
}

func normalizeObject(record properties, source, convention string) ([]properties, error) {
	switch convention {
	case "settings":
		keys := make([]string, 0, len(record))
		for key := range record {
			keys = append(keys, key)
		}
		slices.Sort(keys)
		rows := make([]properties, 0, len(keys))
		for _, key := range keys {
			rows = append(rows, identify("setting", key, properties{"value": record[key]}))
		}
		return rows, nil
	case "bindings":
		var list []properties
		if err := json.Unmarshal(record["bindings"], &list); err != nil {
			return nil, err
		}
		normalizeBindings(list)
		return list, nil
	case "themes":
		return []properties{identify("theme", "custom", record)}, nil
	case "reader":
		name := stringField(record, "name")
		if name == "" {
			file := filepath.Base(source)
			name = strings.TrimSuffix(file, filepath.Ext(file))
			record["name"], _ = json.Marshal(name)
		}
		return []properties{identify("reader", name, record)}, nil
	default:
		return []properties{record}, nil
	}
}

func stringField(fields properties, name string) string {
	var value string
	_ = json.Unmarshal(fields[name], &value)
	return value
}

func identify(kind, id string, record properties) properties {
	record["kind"], _ = json.Marshal(kind)
	record["id"], _ = json.Marshal(id)
	return record
}

func normalizeBindings(list []properties) {
	for index, record := range list {
		if record == nil || isDefinition(record) {
			continue
		}
		// Legacy rows are ordered overrides, including intentional unbinds
		// and duplicate chords with distinct scopes or guards.
		identify("binding", fmt.Sprintf("legacy:%d", index+1), record)
	}
}
