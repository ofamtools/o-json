package main

import (
	"fmt"
	"ofam.dev/ochazuke/core"
	"ofam.dev/ochazuke/traits"
)

// --- navigation ------------------------------------------------------------------------

// moveIdx applies a vertical motion to a cursor over total rows.
func moveIdx(cur, total, page int, c core.Command) int {
	if c.Count > 0 && (c.ID == "motion.top" || c.ID == "motion.bottom") {
		return min(c.Count-1, max(total-1, 0))
	}
	viewport, _, _ := traits.ViewportStep(traits.ViewportState{Cursor: cur, Total: total, Height: page}, traits.ViewportConfig{}, c)
	return viewport.Cursor
}

func (a *App) treeMotion(s core.State, c core.Command) (core.State, []core.Effect) {
	b := a.cur()
	u := a.bufUI(b)
	if p, ok := dataTrailPath(c); ok {
		a.revealStructure(b, u, p)
		a.selectStructure(p)
		return s, nil
	}
	rows := a.structRows(b)
	if len(rows) == 0 {
		return s, nil
	}
	i := min(u.cursor, len(rows)-1)
	r := rows[i]
	switch c.ID {
	case "motion.left":
		if r.open && r.depth > 0 {
			u.open[r.s.Path.String()] = false
		} else {
			for j := i - 1; j >= 0; j-- {
				if rows[j].depth < r.depth {
					i = j
					break
				}
			}
		}
	case "motion.right":
		if len(r.s.Children) > 0 && !r.open {
			u.open[r.s.Path.String()] = true
		} else if r.open {
			i++
		}
	case "motion.start", "motion.end":
	default:
		i = moveIdx(i, len(rows), a.geometry().rows(), c)
	}
	rows = a.structRows(b)
	u.cursor = min(i, len(rows)-1)
	a.selectStructure(rows[u.cursor].s.Path)
	return s, nil
}

func (a *App) nestedMotion(s core.State, c core.Command) (core.State, []core.Effect) {
	w := a.active()
	b := a.buf(w.buf)
	u := a.bufUI(b)
	v := a.display(b)
	if p, ok := dataTrailPath(c); ok {
		a.selectData(p)
		return s, nil
	}
	rows, _ := a.nestedRows(w, v)
	if len(rows) == 0 {
		return s, nil
	}
	i := a.nestedCursor(w, b, rows)
	switch c.ID {
	case "motion.left", "motion.right":
		open := c.ID == "motion.right"
		if w.anchor >= 0 {
			lo, hi, n := min(i, w.anchor), min(max(i, w.anchor), len(rows)-1), 0
			for _, p := range rows[lo : hi+1] {
				if x, _ := AtPath(v, p); childCount(x) > 0 && len(p) > 0 {
					w.open[p.String()], n = open, n+1
				}
			}
			w.anchor = -1
			a.info(fmt.Sprintf("%s %d of the %d selected rows", map[bool]string{true: "unfolded", false: "folded"}[open], n, hi-lo+1))
			return s, nil
		}
		p := rows[i]
		x, _ := AtPath(v, p)
		isOpen := childCount(x) > 0 && w.nestedOpen(p.String(), len(p))
		switch {
		case open && childCount(x) > 0 && !isOpen:
			w.open[p.String()] = true
		case open && isOpen:
			i++
		case !open && isOpen && len(p) > 0:
			w.open[p.String()] = false
		case !open && len(p) > 0:
			a.selectData(p[:len(p)-1])
			return s, nil
		}
	case "motion.start", "motion.end":
	default:
		i = skipAttached(rows, i, moveIdx(i, len(rows), a.geometry().rows(), c))
	}
	rows, _ = a.nestedRows(w, v)
	a.selectData(rows[min(i, len(rows)-1)])
	w.seen = u.focus.String()
	return s, nil
}

func (a *App) prettyMotion(s core.State, c core.Command) (core.State, []core.Effect) {
	w := a.active()
	b := a.buf(w.buf)
	u := a.bufUI(b)
	if p, ok := dataTrailPath(c); ok {
		a.selectData(p)
		return s, nil
	}
	switch c.ID {
	case "motion.left":
		if len(u.focus) > 0 {
			a.selectData(u.focus[:len(u.focus)-1])
		}
	case "motion.right":
		x, _ := AtPath(a.display(b), u.focus)
		done := false
		eachChild(x, func(part PathPart, _ string, _ any) {
			if !done {
				a.selectData(pathJoin(u.focus, part))
				done = true
			}
		})
	case "motion.start", "motion.end":
	default:
		d := a.textDoc(b, w.kv)
		w.line = moveIdx(w.line, len(d.lines), a.geometry().rows(), c)
		if p, ok := d.linePath(w.line); ok {
			a.selectData(p)
		}
		w.seen = u.focus.String()
	}
	return s, nil
}

func (a *App) tableMotion(s core.State, c core.Command) (core.State, []core.Effect) {
	w := a.active()
	b := a.buf(w.buf)
	if p, ok := dataTrailPath(c); ok {
		a.selectData(p)
		return s, nil
	}
	rel, root := a.relation(w, b)
	if len(rel.Rows) == 0 {
		return s, nil
	}
	v := a.display(b)
	row, col := a.tablePosFor(w, b, root, rel.Columns)
	col = max(col, 0)
	switch c.ID {
	case "motion.left":
		col -= c.Times()
	case "motion.right":
		col += c.Times()
	case "motion.start":
		col = 0
	case "motion.end":
		col = len(rel.Columns) - 1
	default:
		row = moveIdx(row, len(rel.Rows), a.geometry().rows()-2, c)
	}
	name := ""
	if n := len(rel.Columns); n > 0 {
		name = rel.Columns[min(max(col, 0), n-1)]
	}
	a.selectData(a.cellPathFor(w, v, root, row, name))
	return s, nil
}

func (a *App) setView(n int) hfn {
	return func(s core.State, c core.Command) (core.State, []core.Effect) {
		w := a.active()
		switch {
		case w.view != n:
			w.view = n
		case n == viewPretty:
			w.kv = !w.kv
		case n == viewRaw:
			w.sub = !w.sub
		}
		w.ed, w.seen, w.anchor = nil, "", -1
		a.info(viewNames[n] + " view · focus " + a.bufUI(a.buf(w.buf)).focus.String())
		return s, nil
	}
}

// paneEnter folds the nested row in the nested view, and otherwise focuses
// the data window (pane.focus {pane: data}).
func (a *App) paneEnter(s core.State, c core.Command) (core.State, []core.Effect) {
	if a.focusScope() == viewScopes[viewNested] {
		return a.nestedMotion(s, core.Command{ID: "motion.right"})
	}
	return a.paneFocus(s, core.Command{ID: "pane.focus", Args: map[string]any{"pane": "data"}})
}

func (a *App) visual(s core.State, c core.Command) (core.State, []core.Effect) {
	w := a.active()
	if w.anchor >= 0 {
		w.anchor = -1
		return s, nil
	}
	b := a.buf(w.buf)
	rows, _ := a.nestedRows(w, a.display(b))
	w.anchor = a.nestedCursor(w, b, rows)
	a.info("VISUAL · j/k extend · h folds · l unfolds · esc cancels")
	return s, nil
}

// --- selection and pipeline ----------------------------------------------------------
