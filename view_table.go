package main

import (
	"fmt"
	"slices"
	"sort"
	"strconv"
	"unicode/utf8"

	"ofam.dev/o-json/subsystems/presentation"
	"ofam.dev/o-json/subsystems/values"

	"ofam.dev/ochazuke/traits"
	"ofam.dev/ochazuke/ui"
)

// tableRoot is the deepest array along the focus path, else the root.
func tableRoot(v any, focus Path) Path {
	for n := len(focus); n > 0; n-- {
		if x, ok := AtPath(v, focus[:n]); ok {
			if _, arr := x.([]any); arr {
				return focus[:n]
			}
		}
	}
	return Path{}
}

func objectField(o Object, key string) any {
	v, _ := Lookup(o, key)
	return v
}

type tableProjection struct {
	relation Relation
	root     Path
	paths    []Path
}

func (a *App) projectTable(w *window, b *Buffer) tableProjection {
	v := a.viewDisplay(b)
	focus := a.dataFocus(w, b)
	target := wildPath(focus)
	if a.focusScope() == scopeTree && b.ID == a.cur().ID {
		if path, ok := a.viewTreePath(b); ok {
			target = path
		}
	}
	if root, pattern, deep := deepArrayFor(InferSchema(v), target); deep {
		elements := matchingElements(v, pattern, a.sourceRevision(b))
		vals, paths := make([]any, len(elements)), make([]Path, len(elements))
		for i, element := range elements {
			vals[i], paths[i] = element.value, element.path
		}
		return tableProjection{relation: TableRelation(vals), root: root, paths: paths}
	}
	root := tableRoot(v, focus)
	value, _ := AtPath(v, root)
	return tableProjection{relation: TableRelation(value), root: root, paths: relationPaths(value, root)}
}

func relationPaths(value any, root Path) []Path {
	switch v := value.(type) {
	case []any:
		paths := make([]Path, len(v))
		for i := range v {
			paths[i] = pathJoin(root, pathIdx(i))
		}
		return paths
	case Object:
		paths := make([]Path, len(v))
		for i, field := range v {
			paths[i] = pathJoin(root, pathKey(field.Key))
		}
		return paths
	default:
		return []Path{root}
	}
}

func tableFocusRow(paths []Path, source values.Revision, target Path) int {
	rows := make([]values.RowIdentity, 0, len(paths))
	for _, path := range paths {
		rows = append(rows, values.NewRowIdentity(values.RowInput{
			Locations: []values.Location{viewLocation(source, path)},
		}))
	}
	row, _ := presentation.NewSelection(presentation.SelectionInput{
		Rows: rows, Target: viewLocation(source, target), Present: true, Descendants: true,
	}).Resolve()
	return row
}

func tableFocusColumn(paths []Path, row int, focus Path, cols []string) int {
	if row < 0 || row >= len(paths) || !pathHasPrefix(focus, paths[row]) {
		return -1
	}
	rest := focus[len(paths[row]):]
	for k := len(rest); k > 0; k-- {
		if col := slices.Index(cols, columnName(rest[:k])); col >= 0 {
			return col
		}
	}
	return -1
}

// relation publishes the current table rows on the command side. The view
// uses the same pure projection directly.
func (a *App) relation(w *window, b *Buffer) (Relation, Path) {
	a.display(b)
	p := a.projectTable(w, b)
	w.rel, w.relPaths = p.relation, p.paths
	return p.relation, p.root
}

func (a *App) tablePosFor(w *window, b *Buffer, _ Path, cols []string) (row, col int) {
	focus := a.dataFocus(w, b)
	row = tableFocusRow(w.relPaths, a.sourceRevision(b), focus)
	return row, tableFocusColumn(w.relPaths, row, focus, cols)
}

// tablePathAt locates a real row in display order.
func (a *App) tablePathAt(w *window, b *Buffer, row int) (Path, bool) {
	p := a.projectTable(w, b)
	if row < 0 || row >= len(p.paths) {
		return nil, false
	}
	return slices.Clone(p.paths[row]), true
}

// tableCellPathAt resolves a cell using the same column window as the view.
func (a *App) tableCellPathAt(w *window, b *Buffer, row, x, width int) (Path, bool) {
	p := a.projectTable(w, b)
	if row < 0 || row >= len(p.paths) {
		return nil, false
	}
	focus := a.dataFocus(w, b)
	selected := tableFocusRow(p.paths, a.sourceRevision(b), focus)
	col := max(tableFocusColumn(p.paths, selected, focus, p.relation.Columns), 0)
	widths := tableColumnWidths(p.relation, col, width)
	first, end := tableColumnWindow(widths, col, w.colOff, width)
	for i := first; i < end; i++ {
		if x >= 0 && x < widths[i] {
			return sourceCellPath(a.viewDisplay(b), p.paths[row], p.relation.Columns[i]), true
		}
		x -= widths[i] + 2
	}
	return slices.Clone(p.paths[row]), true
}

func (a *App) cellPathFor(w *window, v any, root Path, row int, col string) Path {
	if row < 0 || row >= len(w.relPaths) {
		return resolvePath(v, root)
	}
	return sourceCellPath(v, w.relPaths[row], col)
}

func sourceCellPath(v any, base Path, col string) Path {
	if col == "" {
		return base
	}
	p := pathJoin(base, pathKey(col))
	if _, ok := AtPath(v, p); ok {
		return p
	}
	if q, err := ParsePath(col); err == nil {
		if q = pathJoin(base, q...); len(q) > len(base) {
			if _, ok := AtPath(v, q); ok {
				return q
			}
		}
	}
	return base
}

func (a *App) tableNode(w *window, b *Buffer, id string, width int, focus Path, focused, marked bool) (ui.ViewNode, string) {
	p := a.projectTable(w, b)
	rel := p.relation
	row := tableFocusRow(p.paths, a.sourceRevision(b), focus)
	col := tableFocusColumn(p.paths, row, focus, rel.Columns)
	widths := tableColumnWidths(rel, max(col, 0), width)
	off, end := tableColumnWindow(widths, max(col, 0), w.colOff, width)
	columns := make([]any, 0, end-off)
	for j := off; j < end; j++ {
		title := rel.Columns[j]
		if focused && j == col {
			title = "▸" + title
		}
		columns = append(columns, map[string]any{"title": title, "width": widths[j], "key": strconv.Itoa(j)})
	}
	rows := make([]any, 0, len(rel.Rows))
	for _, r := range rel.Rows {
		cells := make([]any, 0, end-off)
		for j := off; j < end; j++ {
			cells = append(cells, singleLine(valueText(objectField(r, rel.Columns[j]))))
		}
		rows = append(rows, cells)
	}
	node := ui.ViewNode{ID: id, Kind: ui.KindTable, Props: map[string]any{"columns": columns, "rows": rows}}
	if marked && row >= 0 && row < len(rel.Rows) {
		node.Props["selected"] = row
		if focused && col >= off && col < end {
			node.Props["selectedCol"] = col - off
		}
	}
	rootLabel := p.root.String()
	if hasWild(p.root) {
		rootLabel = pathJoin(p.root, wildPart).String()
	}
	extra := fmt.Sprintf(" · %s · %d rows × %d cols", rootLabel, len(rel.Rows), len(rel.Columns))
	if off > 0 || end < len(rel.Columns) {
		extra += fmt.Sprintf(" · cols %d-%d", off+1, end)
	}
	return node, extra
}

func tableColumnWidths(rel Relation, col, width int) []int {
	widths := make([]int, len(rel.Columns))
	for j, name := range rel.Columns {
		widths[j] = utf8.RuneCountInString(name) + 1
		for _, r := range rel.Rows[:min(len(rel.Rows), 500)] {
			s := singleLine(valueText(objectField(r, name)))
			widths[j] = max(widths[j], utf8.RuneCountInString(s))
		}
		if j != col {
			widths[j] = min(widths[j], 24)
		}
		widths[j] = min(widths[j], width)
	}
	return widths
}

// tableColumnWindow projects whole columns from the horizontal scroll trait's
// cell-coordinate window. The renderer owns vertical reveal independently.
func tableColumnWindow(widths []int, col, from, width int) (int, int) {
	n := len(widths)
	if n == 0 {
		return 0, 0
	}
	starts := make([]int, n+1)
	for i, w := range widths {
		starts[i+1] = starts[i] + w + 2
	}
	col, from = min(max(col, 0), n-1), min(max(from, 0), n-1)
	state := traits.ScrollState{OffsetX: starts[from], ViewW: width, ContentW: starts[n] - 2}
	span := traits.ItemSpan{X: starts[col], W: widths[col]}
	offset := traits.ScrollRevealX(state, traits.ScrollConfig{}, span).OffsetX
	start := min(col, sort.Search(n, func(i int) bool { return starts[i] >= offset }))
	end := sort.Search(n, func(i int) bool { return starts[i]+widths[i] > starts[start]+width })
	return start, max(end, col+1)
}
