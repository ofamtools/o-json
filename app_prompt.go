package main

import (
	"context"
	"ofam.dev/ochazuke/core"
	"ofam.dev/ochazuke/widgets/input"
	"slices"
	"strconv"
	"strings"
)

// --- prompts: filter, rename, jq, save path -----------------------------------------------

var matchModes = []string{"substring", "fuzzy", "regex"}

func (a *App) openPrompt(kind, label, text string, root Path, field string) {
	ed := input.New(text, false)
	ed.HandleKey("A")
	a.prompt = &prompt{kind: kind, label: label, ed: ed, root: root, field: field}
}

func (a *App) filterOpen(s core.State, c core.Command) (core.State, []core.Effect) {
	if c.ID == "filter.all" {
		b := a.cur()
		v := a.display(b)
		var root Path
		if a.focusScope() == scopeTree {
			if tp, ok := a.treePath(); ok {
				if ar, _, deep := deepArrayFor(InferSchema(v), tp); deep {
					root = ar
				} else if n := InferSchema(v).Find(tp); n != nil && (n.Type == "array" || n.Types["array"] > 0) {
					root = slices.Clone(tp)
				} else {
					for k := len(tp) - 1; k >= 0; k-- {
						if isWildPart(tp[k]) {
							root = slices.Clone(tp[:k])
							break
						}
					}
				}
			}
		} else if w := a.active(); w.view == viewTable {
			_, root = a.relation(w, b)
		}
		if root == nil {
			root = tableRoot(v, a.curUI().focus)
		}
		a.openPrompt("filter", "/ ["+a.match+"]", "", root, "")
		return s, nil
	}
	root, field, ok := a.fieldCtx()
	if !ok {
		a.warn("focus a column to filter by")
		return s, nil
	}
	a.openPrompt("field", "f "+field+" (==, !=, >, <, ~re, or contains)", "", root, field)
	return s, nil
}

// filterOp reads the prompt as a filter step; ok is false for other prompts
// and an empty query.
func (a *App) filterOp(p *prompt) (Operation, bool) {
	q := p.ed.Value()
	switch p.kind {
	case "filter":
		return Operation{Kind: "filter", Mode: a.match, Query: q}, q != ""
	case "field":
		mode := "contains"
		for _, pre := range [...][2]string{{"==", "eq"}, {"!=", "ne"}, {">", "gt"}, {"<", "lt"}, {"~", "regex"}, {"=", "eq"}} {
			if rest, ok := strings.CutPrefix(q, pre[0]); ok {
				mode, q = pre[1], strings.TrimSpace(rest)
				break
			}
		}
		return Operation{Kind: "filter", Field: p.field, Mode: mode, Query: q}, q != ""
	}
	return Operation{}, false
}

func (a *App) modeCycle(s core.State, c core.Command) (core.State, []core.Effect) {
	a.match = matchModes[(slices.Index(matchModes, a.match)+1)%len(matchModes)]
	if p := a.prompt; p != nil && p.kind == "filter" {
		p.label = "/ [" + a.match + "]"
	}
	a.info("match mode: " + a.match)
	return s, nil
}

func (a *App) promptKey(s core.State, c core.Command) (core.State, []core.Effect) {
	p := a.prompt
	if p == nil {
		return s, nil
	}
	before := p.ed.Value()
	p.ed.HandleInput(c.Arg("key"), c.Arg("text"))
	if p.kind == "jq" && p.ed.Value() != before {
		return s, []core.Effect{a.jqEffect(p.ed.Value())}
	}
	return s, nil
}

func (a *App) promptCancel(s core.State, c core.Command) (core.State, []core.Effect) {
	p := a.prompt
	a.prompt = nil
	running := a.jq.running
	a.jq.ok, a.jq.ready, a.jq.running, a.jq.err = false, false, false, ""
	if p != nil && p.kind == "jq" && running {
		// A no-op run in the jq slot makes the shell cancel the running
		// query (its result is dropped); this one dispatches nothing.
		a.info("jq query cancelled")
		return s, []core.Effect{core.AsyncEffect{Slot: "jq", Run: func(context.Context) (any, error) { return nil, nil }}}
	}
	return s, nil
}

func (a *App) promptAccept(s core.State, c core.Command) (core.State, []core.Effect) {
	p := a.prompt
	if p == nil {
		return s, nil
	}
	a.prompt = nil
	text := strings.TrimSpace(p.ed.Value())
	switch p.kind {
	case "filter", "field":
		if op, ok := a.filterOp(p); ok {
			a.applyAt(p.root, op)
		}
	case "rename":
		if text != "" && text != p.field {
			a.applyAt(p.root, Operation{Kind: "rename", Field: p.field, Name: text})
		}
	case "entries":
		if text == "" {
			text = "key"
		}
		if !a.applyAt(p.root, Operation{Kind: "object-array", Name: text}) {
			a.prompt = p // keep the form open to pick another name
		}
	case "wrap-object":
		if text == "" {
			text = "value"
		}
		a.applyAt(p.root, Operation{Kind: "wrap-object", Name: text})
	case "nest":
		if text == "" {
			text = "group"
		}
		a.curUI().sel = nil
		a.applyAt(p.root, Operation{Kind: "nest", Name: text, Fields: p.fields})
	case "saveas":
		return a.write(s, core.Command{Args: map[string]any{"path": text, "format": a.saveFormat}})
	case "reader-tool-filter":
		if a.reader != nil {
			a.readerState.Patterns[p.field] = text
			w := a.active()
			w.readerIdx, w.readerOff = 0, 0
			a.syncReaderFocus(w, a.buf(w.buf), a.readerEntries(a.buf(w.buf)))
			if text == "" {
				a.info("tool filter cleared")
			} else {
				a.info("tool filter: /" + text + "/")
			}
		}
	case "recipe-save":
		if text != "" {
			return a.recipeSave(s, core.Command{Args: map[string]any{"path": text}})
		}
	case "jq":
		if !a.jq.ready || !a.jq.ok || !a.currentQuery(a.jq.token) {
			a.prompt = p
			switch {
			case a.jq.running:
				a.info("jq is still running · enter again when it finishes · esc cancels")
			case a.jq.err != "":
				a.warn("the jq query has no result: " + a.jq.err)
			default:
				a.warn("the jq query has no result yet")
			}
			return s, nil
		}
		out, err := FormatJSON(a.jq.val, true)
		if err != nil {
			a.fail("jq result: " + err.Error())
			return s, nil
		}
		nb := NewScratch()
		nb.SetRaw(string(out))
		nb.Name = "jq: " + clipText(text, 30)
		a.ring.Add(nb)
		a.attach(nb)
		a.jq.ok = false
		a.note("opened the jq result in buffer " + strconv.Itoa(nb.ID) + " · ctrl+6 goes back")
	}
	return s, nil
}
