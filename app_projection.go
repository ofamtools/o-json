package main

import (
	"fmt"
	"ofam.dev/o-json/subsystems/values"
	"strconv"
)

func (a *App) preview(b *Buffer) any {
	u := a.bufUI(b)
	k := fmt.Sprintf("%d:%d:%d:%d:%t", b.Revision().Generation(), u.ver, len(b.Pipeline), len(b.RawText), b.ParseErr == nil)
	if u.prevKey != k || !u.previewRevision.Equal(b.Revision()) {
		u.previewRevision = b.Revision()
		u.prevKey, u.preview, u.tree = k, b.Value, b.Structure
		u.previewChange = nil
		if len(b.Pipeline) > 0 {
			change, err := EvaluateOperations(b.Value, b.Revision(), b.Pipeline)
			if err == nil {
				u.preview, u.previewChange = operationLegacyValue(change.Value()), &change
				u.tree = InferSchema(u.preview)
			} else {
				a.fail("pipeline: " + err.Error())
			}
		}
		if u.tree == nil && u.preview != nil {
			u.tree = InferSchema(u.preview)
		}
	}
	return u.preview
}

func (a *App) schema(b *Buffer) *Schema { a.preview(b); return a.bufUI(b).tree }

// display is what the data views show: the preview, narrowed by a live
// field selection, a filter being typed, or the jq bar's last result.
func (a *App) display(b *Buffer) any {
	v := a.preview(b)
	u := a.bufUI(b)
	key := u.prevKey
	for _, p := range u.sel {
		key += "|" + p.String()
	}
	p := a.prompt
	live := p != nil && b.ID == a.cur().ID
	if live {
		key += fmt.Sprintf("|%s:%s:%s:%d", p.kind, p.ed.Value(), a.match, a.jq.seq)
	}
	if u.dispKey == key {
		return u.disp
	}
	// The selection and the live filter run as the same steps J and y j
	// see. A filter still being typed that does not run (a half regex)
	// leaves the selection's result on screen.
	sel := a.visualSteps(b, false)
	v, u.displayChanges[0] = projectDisplay(v, b.Revision(), sel)
	u.displayChanges[1] = nil
	if live {
		if steps := a.visualSteps(b, true)[len(sel):]; len(steps) > 0 {
			v, u.displayChanges[1] = projectDisplay(v, b.Revision(), steps)
		} else if p.kind == "jq" && a.jq.ok {
			v = a.jq.val
		}
	}
	u.dispKey, u.disp = key, v
	return v
}

func projectDisplay(value any, revision values.Revision, steps []Operation) (any, *values.Change) {
	if len(steps) == 0 {
		return value, nil
	}
	change, err := EvaluateOperations(value, revision, steps)
	if err != nil {
		return value, nil
	}
	return operationLegacyValue(change.Value()), &change
}

func (a *App) textDoc(b *Buffer, kv bool) *textDoc {
	u := a.bufUI(b)
	v := a.display(b)
	if key := u.dispKey + "|" + strconv.FormatBool(kv); u.dKey != key {
		u.dKey, u.doc = key, prettyDoc(v)
		if kv {
			u.doc = kvDoc(v)
		}
	}
	return u.doc
}
