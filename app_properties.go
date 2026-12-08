package main

import (
	"context"
	"encoding/json"
	"fmt"
	"maps"

	"ofam.dev/o-json/subsystems/presentation"
	"ofam.dev/ochazuke/core"
	"ofam.dev/ochazuke/ui"
	"ofam.dev/ochazuke/widgets/input"
	"ofam.dev/ochazuke/widgets/picker"
)

const (
	settingsPage  = "__settings"
	propertyModal = "property-edit"
)

type propertyDraft struct {
	edit  core.Command
	input *input.Model
	text  bool
}

func (a *App) settingsOpen(s core.State, c core.Command) (core.State, []core.Effect) {
	return a.pageBuiltin(s, core.Command{ID: core.CmdPageOpen, Args: map[string]any{
		"id": settingsPage, "mode": "settings",
	}})
}

func (a *App) pageBuiltin(s core.State, c core.Command) (core.State, []core.Effect) {
	result := focusEngine.Step(s, nil, core.CommandEvent{Command: c})
	return result.State, result.Effects
}

func (a *App) runtimeView(s core.State) ui.ViewNode {
	if s.ActivePage == pageID {
		if draft, ok := s.ActiveFrame().Data.(*propertyDraft); ok {
			root := a.view(closeModal(s, propertyModal))
			root.Children = append(root.Children, a.propertyOverlay(draft))
			return root
		}
		return a.view(s)
	}
	page, ok := a.catalog.Page(s.ActivePage)
	if !ok {
		return a.view(s)
	}
	for _, p := range a.pageProperties(s.Pages[s.ActivePage]) {
		page.Children = append(page.Children, presentation.NewPropertyPresenter(p).Project())
	}
	root := ui.ViewNode{ID: s.ActivePage, Kind: ui.KindScroll, Children: []ui.ViewNode{page}}
	for _, modal := range s.Modals {
		child := a.modalView(modal)
		if draft, ok := modal.Data.(*propertyDraft); ok {
			child = a.propertyOverlay(draft)
		}
		root.Children = append(root.Children, child)
	}
	return root
}

func (a *App) pageProperties(frame core.Frame) []presentation.PropertyValue {
	if ref, ok := frame.Data.(core.Ref); ok {
		return a.catalog.PropertyValues(ref)
	}
	if frame.ID == settingsPage {
		return a.catalog.SettingsProperties()
	}
	return nil
}

func (a *App) propertyOverlay(draft *propertyDraft) ui.ViewNode {
	page, _ := a.catalog.Page(propertyModal)
	editor := draft.input.View(propertyModal + ".value")
	editor.Title = draft.edit.Arg("property")
	page.Children = append(page.Children, editor)
	return ui.ViewNode{ID: propertyModal, Kind: ui.KindOverlay, Children: []ui.ViewNode{page}}
}

func (a *App) editProperty(s core.State, c core.Command) (core.State, []core.Effect) {
	if _, hasValue := c.Args["value"]; hasValue {
		return a.applyProperty(s, c)
	}
	if c.Target == nil {
		return s, nil
	}
	for _, property := range a.catalog.PropertyValues(*c.Target) {
		if property.Edit.Arg("property") == c.Arg("property") {
			return a.openProperty(s, property)
		}
	}
	return s, nil
}

func (a *App) openProperty(s core.State, property presentation.PropertyValue) (core.State, []core.Effect) {
	presenter := presentation.NewPropertyPresenter(property)
	edit := presenter.Edit()
	if _, toggle := edit.Args["value"]; toggle {
		return a.applyProperty(s, edit)
	}
	if choices := presenter.Choices(); len(choices) != 0 {
		items := make([]picker.Item, 0, len(choices))
		for _, value := range choices {
			items = append(items, picker.Item{ID: value, Title: value, Data: value})
		}
		m := picker.New(property.Label, items)
		m.Scope = "pick"
		return openModal(s, modalPick, "pick", &pickModal{m: m, action: edit}), nil
	}
	text, stringValue := property.Value.(string)
	if !stringValue {
		data, err := json.Marshal(property.Value)
		if err != nil {
			a.fail(err.Error())
			return s, nil
		}
		text = string(data)
	}
	ed := input.New(text, false)
	ed.HandleKey("A")
	draft := &propertyDraft{edit: edit, input: ed, text: stringValue}
	return openModal(s, propertyModal, propertyModal, draft), nil
}

func (a *App) propertyInput(s core.State, c core.Command) (core.State, []core.Effect) {
	draft, _ := modalData(s, propertyModal).(*propertyDraft)
	if draft == nil {
		return s, nil
	}
	switch c.ID {
	case "prompt.cancel":
		return closeModal(s, propertyModal), nil
	case "prompt.accept":
		c = draft.edit
		c.Args = maps.Clone(c.Args)
		value, err := draft.value()
		if err != nil {
			a.warn(err.Error())
			return s, nil
		}
		c.Args["value"] = value
		return a.applyProperty(closeModal(s, propertyModal), c)
	default:
		draft.input.HandleInput(c.Arg("key"), c.Arg("text"))
		return s, nil
	}
}

func (d *propertyDraft) value() (any, error) {
	if d.text {
		return d.input.Value(), nil
	}
	var value any
	err := json.Unmarshal([]byte(d.input.Value()), &value)
	return value, err
}

func (a *App) applyProperty(s core.State, c core.Command) (core.State, []core.Effect) {
	if err := a.catalog.Apply(context.Background(), c); err != nil {
		a.fail(err.Error())
		return s, nil
	}
	a.loadInteractionConfig(a.catalog.Settings(), a.catalog.Modes(), a.catalog.Bindings(), a.catalog.Specs())
	a.theme = a.catalog.Theme()
	a.info(fmt.Sprintf("updated %s", c.Arg("property")))
	return s, []core.Effect{core.CustomEffect{Kind: "catalog.changed"}}
}
