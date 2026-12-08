package main

import (
	"maps"
	"ofam.dev/ochazuke/core"
	"ofam.dev/ochazuke/widgets/input"
	"ofam.dev/ochazuke/widgets/picker"
	"strconv"
	"strings"
)

// --- palette, pickers, help ----------------------------------------------------------------

// exCommand reads a palette query as a vim command line.
func exCommand(q string) (string, map[string]any, bool) {
	f := strings.Fields(q)
	if len(f) == 0 {
		return "", nil, false
	}
	arg := strings.Join(f[1:], " ")
	switch f[0] {
	case "w":
		return "file.write", map[string]any{"path": arg}, true
	case "q":
		return "app.close", nil, true
	case "q!":
		return "app.quit", nil, true
	case "bn":
		return "buffer.next", nil, true
	case "bp", "bN":
		return "buffer.prev", nil, true
	case "b":
		if arg == "" {
			return "buffer.pick", nil, true
		}
		return "buffer.switch", map[string]any{"id": arg}, true
	case "e":
		return "file.load", map[string]any{"path": arg}, true
	case "enew", "new":
		return "buffer.new", nil, true
	case "set", "settings":
		return "settings.open", nil, true
	case "vs", "vsplit":
		return "window.split", nil, true
	case "reader":
		if arg == "" {
			return "reader.select", nil, true
		}
		return "reader.set", map[string]any{"name": arg}, true
	case "recipe":
		if len(f) >= 2 && f[1] == "save" {
			return "recipe.save", map[string]any{"path": strings.Join(f[2:], " ")}, true
		}
		if len(f) >= 2 && f[1] == "load" {
			return "recipe.load", map[string]any{"path": strings.Join(f[2:], " ")}, true
		}
		return "recipe.save", map[string]any{"path": arg}, true
	}
	return "", nil, false
}

func (a *App) paletteOpen(s core.State, c core.Command) (core.State, []core.Effect) {
	var items []picker.Item
	for _, spec := range a.specs {
		if spec.HasTag("user") {
			items = append(items, picker.Item{ID: spec.ID, Title: spec.ID, Subtitle: spec.Description, Keywords: append([]string{spec.Description}, a.catalog.VerbAliases(spec.ID)...)})
		}
	}
	m := picker.New("Commands", items)
	m.Scope, m.Placeholder, m.MatchMode = "pick", "filter commands, or :w :q :bn :bp :b N :e PATH :enew :vs", picker.MatchMode(a.match)
	return openModal(s, modalPick, "pick", &pickModal{kind: "palette", m: m}), nil
}

func (a *App) pickCmd(s core.State, c core.Command) (core.State, []core.Effect) {
	pm, _ := modalData(s, modalPick).(*pickModal)
	if pm == nil {
		return s, nil
	}
	switch c.ID {
	case "pick.insert":
		pm.m.AppendQuery(c.Arg("text"))
	case "pick.backspace":
		pm.m.BackspaceQuery()
	case "pick.close":
		return closeModal(s, modalPick), nil
	default:
		if id, args, ok := exCommand(pm.m.Query); ok && c.ID == picker.CmdConfirm && pm.kind == "palette" {
			return closeModal(s, modalPick), []core.Effect{dispatch(id, args)}
		}
		pm.m.PageSize = max(a.h*70/100-4, 1)
		picked, _ := pm.m.HandleCommand(c)
		if picked == nil {
			if c.ID == picker.CmdConfirm && pm.kind == "nest" {
				if name := strings.TrimSpace(pm.m.Query); name != "" {
					s = closeModal(s, modalPick)
					a.curUI().sel = nil
					a.applyAt(pm.target, Operation{Kind: "nest", Name: name, Fields: pm.fields})
				}
			}
			return s, nil
		}
		s = closeModal(s, modalPick)
		if pm.action.ID != "" {
			edit := pm.action
			edit.Args = maps.Clone(edit.Args)
			edit.Args["value"] = picked.Data
			return a.applyProperty(s, edit)
		}
		switch pm.kind {
		case "palette":
			return s, []core.Effect{dispatch(picked.ID, nil)}
		case "buffers":
			return s, []core.Effect{dispatch("buffer.switch", map[string]any{"id": picked.ID})}
		case "format":
			a.saveFormat = picked.ID
			return a.saveDir(s)
		case "reader":
			a.activateReader(picked.ID)
		case "grain":
			op := pm.op
			if picked.ID == "cross" {
				op.Cross = true
			} else if i, err := strconv.Atoi(picked.ID); err == nil {
				op.Grain = pm.paths[i]
			}
			a.doFlatten(op)
		case "nest":
			if name, ok := strings.CutPrefix(picked.ID, "into:"); ok {
				a.curUI().sel = nil
				a.applyAt(pm.target, Operation{Kind: "nest", Name: name, Fields: pm.fields})
			} else {
				a.openPrompt("nest", "new nested object key for "+strings.Join(pm.fields, ", "), "", pm.target, "")
				a.prompt.fields = pm.fields
			}
		case "jqbuilder":
			if p := a.prompt; p != nil && p.kind == "jq" {
				for _, ch := range jqChips {
					if ch.name == picked.ID {
						p.ed = input.New(p.ed.Value()+a.jqStageSnippet(ch), false)
						p.ed.HandleKey("A")
						return s, []core.Effect{a.jqEffect(p.ed.Value())}
					}
				}
			}
		case "convert":
			switch picked.ID {
			case "keyby":
				root := pm.target
				if len(pm.paths) > 0 {
					root = pm.paths[0]
				}
				a.applyAt(root, Operation{Kind: "array-object", Field: pm.field})
			case "entries":
				a.openPrompt("entries", "entries of "+pm.target.String()+" · key column name", "key", pm.target, "")
			case "object-values":
				a.applyAt(pm.target, Operation{Kind: "object-values"})
			case "object-keys":
				a.applyAt(pm.target, Operation{Kind: "object-keys"})
			case "wrap-object":
				def := "data"
				if v, ok := AtPath(a.display(a.cur()), pm.target); ok {
					if _, isArr := v.([]any); isArr {
						def = "items"
					} else if _, isObj := v.(Object); !isObj {
						def = "value"
					}
				}
				a.openPrompt("wrap-object", "wrap "+pm.target.String()+" under object key", def, pm.target, "")
			case "wrap-array":
				a.applyAt(pm.target, Operation{Kind: "wrap-array"})
			}
		}
	}
	return s, nil
}
