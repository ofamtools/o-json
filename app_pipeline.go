package main

import (
	"fmt"
	"ofam.dev/ochazuke/core"
	"ofam.dev/ochazuke/widgets/picker"
	"slices"
	"strconv"
	"strings"
)

func (a *App) treePath() (Path, bool) {
	rows := a.structRows(a.cur())
	if len(rows) == 0 {
		return nil, false
	}
	return rows[min(a.curUI().cursor, len(rows)-1)].s.Path, true
}

func (a *App) selectToggle(s core.State, c core.Command) (core.State, []core.Effect) {
	p, ok := a.treePath()
	if !ok {
		a.info("space selects fields in the structure tree: it has no rows")
		return s, nil
	}
	u := a.curUI()
	if i := slices.IndexFunc(u.sel, func(q Path) bool { return q.String() == p.String() }); i >= 0 {
		u.sel = slices.Delete(u.sel, i, i+1)
	} else {
		u.sel = append(u.sel, p)
	}
	a.info(fmt.Sprintf("%d field(s) selected · the data view shows the projection · F flattens · p keeps it", len(u.sel)))
	return s, nil
}

func (a *App) selectClear(s core.State, c core.Command) (core.State, []core.Effect) {
	u := a.curUI()
	switch w := a.active(); {
	case w.anchor >= 0:
		w.anchor = -1
	case len(u.sel) > 0:
		u.sel = nil
		a.info("selection cleared")
	}
	return s, nil
}

// openScope is the path the steps after ops would update in place, nil
// when they apply to the whole document.
func openScope(ops []Operation) Path {
	var scope Path
	for _, op := range ops {
		if op.Kind == "scope" {
			scope = nil
			if op.Mode == "" {
				scope = op.Path
			}
		}
	}
	return scope
}

// scopedSteps are the steps that run op on the values at root only: a
// temporary scope, op, and a scope back to the document, so later steps
// are not narrowed. after is the pipeline the steps follow.
func scopedSteps(after []Operation, root Path, op Operation) []Operation {
	switch {
	case len(root) > 0:
		return []Operation{{Kind: "scope", Path: slices.Clone(root)}, op, {Kind: "scope", Path: Path{}}}
	case len(openScope(after)) > 0:
		return []Operation{{Kind: "scope", Path: Path{}}, op}
	}
	return []Operation{op}
}

// lastStep is the pipeline's last step and the root scopedSteps ran it at.
func lastStep(ops []Operation) (Operation, Path, bool) {
	n := len(ops)
	if n >= 3 && ops[n-1].Kind == "scope" && len(ops[n-1].Path) == 0 && ops[n-3].Kind == "scope" && ops[n-3].Mode == "" && ops[n-2].Kind != "scope" {
		return ops[n-2], ops[n-3].Path, true
	}
	if n >= 1 && ops[n-1].Kind != "scope" && len(openScope(ops[:n-1])) == 0 {
		return ops[n-1], Path{}, true
	}
	return Operation{}, nil, false
}

// applyAt appends op to the current buffer's pipeline, run on the values at
// root only, as one undo step. Shape changes put the focus on root, where
// the new shape is; other steps keep it (sync trims it to what remains).
func (a *App) applyAt(root Path, op Operation) bool {
	b := a.cur()
	u := a.bufUI(b)
	if err := b.ApplySteps(scopedSteps(b.Pipeline, root, op)...); err != nil {
		a.fail(op.Kind + ": " + err.Error())
		return false
	}
	switch op.Kind {
	case "array-object", "object-array", "group", "flatten", "project":
		u.focus = slices.Clone(root)
	}
	a.touch(b)
	a.follow = true
	a.note(op.Kind + " added · u undoes · jq: " + SynthesizeJQ(b.Pipeline))
	return true
}

// visualSteps are the steps the data views show on top of the pipeline:
// the live field selection as a project step and, while a filter is being
// typed (live), that filter at its root. J and y j use the same steps
// (without the prompt), so the jq matches what is on screen.
func (a *App) visualSteps(b *Buffer, live bool) []Operation {
	u := a.bufUI(b)
	var out []Operation
	if len(u.sel) > 0 {
		v := a.preview(b)
		if op, err := ResolveOperation(v, Operation{Kind: "project", Paths: u.sel}); err == nil {
			out = append(out, scopedSteps(b.Pipeline, nil, op)...)
		}
	}
	if p := a.prompt; live && p != nil && b.ID == a.cur().ID {
		if op, ok := a.filterOp(p); ok {
			out = append(out, scopedSteps(append(slices.Clone(b.Pipeline), out...), p.root, op)...)
		}
	}
	return out
}

// visualPipeline is the pipeline plus the visual steps: what y j copies
// and J starts from.
func (a *App) visualPipeline(b *Buffer) []Operation {
	return append(slices.Clone(b.Pipeline), a.visualSteps(b, false)...)
}

func (a *App) project(s core.State, c core.Command) (core.State, []core.Effect) {
	u := a.curUI()
	if len(u.sel) == 0 {
		a.warn("select fields first: space in the structure tree")
		return s, nil
	}
	paths := u.sel
	u.sel = nil
	a.applyAt(nil, Operation{Kind: "project", Paths: paths})
	return s, nil
}

func leafPaths(s *Schema) []Path {
	if len(s.Children) == 0 {
		return []Path{s.Path}
	}
	var out []Path
	for _, c := range s.Children {
		out = append(out, leafPaths(c)...)
	}
	return out
}

// flatten turns the selected fields (or every leaf under the tree cursor)
// into rows at the deepest array. Unrelated sibling arrays ask which one is
// the row grain.
func (a *App) flatten(s core.State, c core.Command) (core.State, []core.Effect) {
	b := a.cur()
	u := a.bufUI(b)
	paths := slices.Clone(u.sel)
	if len(paths) == 0 {
		rows := a.structRows(b)
		if len(rows) == 0 {
			a.warn("nothing to flatten")
			return s, nil
		}
		paths = leafPaths(rows[min(u.cursor, len(rows)-1)].s)
	}
	op := Operation{Kind: "flatten", Paths: paths, Inner: a.inner}
	if sib := SiblingArrays(a.preview(b), paths); len(sib) > 0 {
		var items []picker.Item
		for i, p := range sib {
			items = append(items, picker.Item{ID: strconv.Itoa(i), Title: p.String(), Subtitle: "one row per element of " + p.String()})
		}
		items = append(items, picker.Item{ID: "cross", Title: "cross product", Subtitle: "one row per combination of every array"})
		m := picker.New("Row grain: these arrays are unrelated", items)
		m.Scope = "pick"
		return openModal(s, modalPick, "pick", &pickModal{kind: "grain", m: m, paths: sib, op: op}), nil
	}
	a.doFlatten(op)
	return s, nil
}

func (a *App) doFlatten(op Operation) {
	u := a.curUI()
	u.sel, u.focus = nil, Path{}
	if a.applyAt(nil, op) {
		a.active().view = viewTable
	}
}

func (a *App) innerToggle(s core.State, c core.Command) (core.State, []core.Effect) {
	a.inner = !a.inner
	a.info(map[bool]string{true: "flatten: inner join (parents with empty arrays are dropped)", false: "flatten: left join (empty arrays keep the parent row)"}[a.inner])
	return s, nil
}

func (a *App) sortCycle(s core.State, c core.Command) (core.State, []core.Effect) {
	root, field, ok := a.fieldCtx()
	if !ok {
		a.warn("focus a column to sort by")
		return s, nil
	}
	b := a.cur()
	// Pressing s again on the column the last step sorted (at the same
	// root) takes that step back: ascending turns descending, then off.
	if last, at, ok := lastStep(b.Pipeline); ok && last.Kind == "sort" && last.Field == field && at.String() == root.String() && len(b.Undo) > 0 && b.Undo[len(b.Undo)-1].Raw == b.RawText {
		b.UndoStep()
		a.touch(b)
		if last.Desc {
			a.info("sort by " + field + " removed")
			return s, nil
		}
		a.applyAt(root, Operation{Kind: "sort", Field: field, Desc: true})
		return s, nil
	}
	a.applyAt(root, Operation{Kind: "sort", Field: field})
	return s, nil
}

func (a *App) history(s core.State, c core.Command) (core.State, []core.Effect) {
	b := a.cur()
	n := 0
	for range c.Times() {
		if (c.ID == "history.undo" && !b.UndoStep()) || (c.ID == "history.redo" && !b.RedoStep()) {
			break
		}
		n++
	}
	a.touch(b)
	a.follow = true
	if n == 0 {
		a.info("nothing to " + strings.TrimPrefix(c.ID, "history."))
	} else {
		a.note(fmt.Sprintf("%s %d step(s) · pipeline has %d", strings.TrimPrefix(c.ID, "history."), n, len(b.Pipeline)))
	}
	return s, nil
}
