package main

import (
	"maps"
	"slices"

	"ofam.dev/o-json/subsystems/catalog"
	"ofam.dev/o-json/subsystems/presentation"
	"ofam.dev/o-json/subsystems/values"
	"ofam.dev/ochazuke/core"
)

type propertyDefinition struct {
	Name        string   `json:"name"`
	Scope       string   `json:"scope"`
	Title       string   `json:"title"`
	Type        string   `json:"type"`
	Options     []string `json:"options"`
	LabelFrom   string   `json:"labelFrom"`
	TypeFrom    string   `json:"typeFrom"`
	OptionsFrom string   `json:"optionsFrom"`
}

func (a *appCatalog) PropertyValues(ref core.Ref) []presentation.PropertyValue {
	definitions := a.Definitions()
	record, ok := definitions.ByKey(values.Ref{Kind: ref.Kind, ID: ref.ID})
	if !ok {
		return nil
	}
	return propertyValues(definitions, record)
}

func (a *appCatalog) SettingsProperties() []presentation.PropertyValue {
	definitions := a.Definitions()
	editors := decodeDefinitions[propertyDefinition](definitions, "property")
	var out []presentation.PropertyValue
	for _, setting := range definitions.ByKind("setting") {
		out = append(out, propertyValue(editors, setting, "value"))
	}
	return out
}

func propertyValues(definitions catalog.Definitions, record catalog.Definition) []presentation.PropertyValue {
	editors := decodeDefinitions[propertyDefinition](definitions, "property")
	keys := slices.Sorted(maps.Keys(record.Properties()))
	out := make([]presentation.PropertyValue, 0, len(keys))
	for _, name := range keys {
		out = append(out, propertyValue(editors, record, name))
	}
	return out
}

func propertyValue(editors []propertyDefinition, record catalog.Definition, name string) presentation.PropertyValue {
	value, _ := record.Property(name)
	key := record.Key()
	input := presentation.PropertyValue{
		ID: key.Kind + ":" + key.ID + "." + name, Label: name, Kind: inferredPropertyKind(value), Value: value,
		Edit: core.Command{
			ID: "property.edit", Target: &core.Ref{Kind: key.Kind, ID: key.ID},
			Args: map[string]any{"property": name},
		},
	}
	if editor, ok := findPropertyDefinition(editors, key.Kind, name); ok {
		return editor.project(record, input)
	}
	return input
}

func findPropertyDefinition(definitions []propertyDefinition, kind, name string) (propertyDefinition, bool) {
	var generic propertyDefinition
	for _, definition := range definitions {
		if definition.Name != name {
			continue
		}
		if definition.Scope == kind {
			return definition, true
		}
		if definition.Scope == "" && generic.Name == "" {
			generic = definition
		}
	}
	return generic, generic.Name != ""
}

func (d propertyDefinition) project(record catalog.Definition, input presentation.PropertyValue) presentation.PropertyValue {
	input.Label = firstText(record, d.LabelFrom, d.Title, input.Label)
	input.Kind = firstText(record, d.TypeFrom, d.Type, input.Kind)
	input.Options = propertyOptions(record, d.OptionsFrom, d.Options)
	return input
}

func firstText(record catalog.Definition, field string, declared, fallback string) string {
	value, _ := record.Property(field)
	if text, _ := value.(string); text != "" {
		return text
	}
	if declared != "" {
		return declared
	}
	return fallback
}

func propertyOptions(record catalog.Definition, field string, declared []string) []string {
	value, exists := record.Property(field)
	if !exists {
		return declared
	}
	list, _ := value.([]any)
	options := make([]string, 0, len(list))
	for _, option := range list {
		if text, ok := option.(string); ok {
			options = append(options, text)
		}
	}
	return options
}

func inferredPropertyKind(value any) string {
	switch v := value.(type) {
	case bool:
		return "bool"
	case float64:
		return "number"
	case []any:
		return "list"
	case map[string]any:
		if v["id"] != nil && v["kind"] != nil {
			return "ref"
		}
		return "object"
	case nil:
		return "null"
	default:
		return "string"
	}
}
