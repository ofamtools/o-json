package presentation

import (
	"fmt"
	"maps"
	"slices"
	"unicode/utf8"

	"ofam.dev/ochazuke/core"
	"ofam.dev/ochazuke/ui"
)

// PropertyValue describes one editable property in any placement.
type PropertyValue struct {
	ID      string
	Label   string
	Kind    string
	Value   any
	Options []string
	Edit    core.Command
}

type PropertyPresenter struct{ input PropertyValue }

func NewPropertyPresenter(input PropertyValue) PropertyPresenter {
	return PropertyPresenter{input: input}
}

// Project renders the property and publishes its edit command through the
// same scope and facts for every property kind.
func (p PropertyPresenter) Project() ui.ViewNode {
	in := p.input
	edit := p.Edit()
	node := ui.ViewNode{
		ID: in.ID, Kind: ui.KindText, Scope: "property", Focusable: true, Ref: edit.Target,
		Props: map[string]any{"text": fmt.Sprintf("%s  %v", in.Label, in.Value)},
		Facts: map[string]any{"property": edit.Args["property"], "value": in.Value, "valueKind": in.Kind},
	}
	if value, ok := in.Value.(bool); ok {
		tone := "badge.off"
		if value {
			tone = "badge.on"
		}
		start := utf8.RuneCountInString(in.Label) + 2
		node.Props["spans"] = []ui.ToneSpan{{From: start, To: start + len(fmt.Sprint(value)), Tone: tone}}
	}
	if edit.ID != "" {
		node.Actions = []ui.ActionHint{{Label: "Edit", Command: edit.ID, Args: edit.Args}}
	}
	return node
}

// Edit opens the property editor, or toggles a boolean directly.
func (p PropertyPresenter) Edit() core.Command {
	edit := p.input.Edit
	edit.Args = maps.Clone(edit.Args)
	if value, ok := p.input.Value.(bool); ok {
		if edit.Args == nil {
			edit.Args = map[string]any{}
		}
		edit.Args["value"] = !value
	}
	return edit
}

// Choices supplies the option labels for a property with fixed choices.
func (p PropertyPresenter) Choices() []string {
	return slices.Clone(p.input.Options)
}
