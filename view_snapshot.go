package main

import (
	"ofam.dev/o-json/subsystems/structure"
	"ofam.dev/o-json/subsystems/values"
	"ofam.dev/ochazuke/core"
)

// preparePresentation runs on the reducer, after paired locations and focus
// have settled. View reads the published values and derives local geometry.
func (a *App) preparePresentation() {
	a.display(a.cur())
	g := a.geometry()
	for i, w := range a.wins {
		b := a.buf(w.buf)
		a.display(b)
		focus := a.dataFocus(w, b)
		seen := focus.String()
		switch w.view {
		case viewNested:
			if w.seen != seen {
				for depth := range focus {
					w.open[focus[:depth].String()] = true
				}
			}
		case viewPretty:
			d := a.textDoc(b, w.kv)
			if w.seen != seen {
				w.line, _, _ = d.focusLines(focus)
			}
			w.off = textViewport(d, w.line, w.off, a.paneRows(g, focus)).Offset
		case viewTable:
			width := paneWidth(g, i)
			p := a.projectTable(w, b)
			row := tableFocusRow(p.paths, a.sourceRevision(b), focus)
			col := max(tableFocusColumn(p.paths, row, focus, p.relation.Columns), 0)
			w.colOff, _ = tableColumnWindow(tableColumnWidths(p.relation, col, width), col, w.colOff, width)
		case viewMarkdown:
			a.prepareMarkdown(w, b, a.paneRows(g, focus))
		}
		w.seen = seen
	}
}

func (a *App) viewDisplay(b *Buffer) any {
	if u := a.uis[b.ID]; u != nil && u.dispKey != "" {
		return u.disp
	}
	return b.Value
}

func (a *App) viewSchema(b *Buffer) *Schema {
	if u := a.uis[b.ID]; u != nil && u.prevKey != "" {
		return u.tree
	}
	return b.Structure
}

func (a *App) viewTreePath(b *Buffer) (Path, bool) {
	u := a.viewBufferUI(b)
	rows := a.visibleStructureRows(b, u)
	if len(rows) == 0 {
		return nil, false
	}
	return rows[min(max(u.cursor, 0), len(rows)-1)].s.Path, true
}

func (a *App) visibleStructureRows(b *Buffer, u *bufUI) []srow {
	var rows []srow
	var walk func(*Schema, int)
	walk = func(node *Schema, depth int) {
		open := len(node.Children) > 0 && u.schemaOpen(node, depth)
		rows = append(rows, srow{node, depth, open})
		if open {
			for _, child := range node.Children {
				walk(child, depth+1)
			}
		}
	}
	if root := a.viewSchema(b); root != nil {
		walk(root, 0)
	}
	return rows
}

func (a *App) viewBufferUI(b *Buffer) *bufUI {
	if u := a.uis[b.ID]; u != nil {
		return u
	}
	return &bufUI{focus: Path{}}
}

func viewLocation(revision values.Revision, path Path) values.Location {
	return values.NewLocation(revision.Ref(), revision, workspacePath(path))
}

func dataTrailPath(c core.Command) (Path, bool) {
	switch path := c.Args["path"].(type) {
	case Path:
		return path, true
	case values.Path:
		parsed, err := ParsePath(path.String())
		return parsed, err == nil
	case string:
		parsed, err := ParsePath(path)
		return parsed, err == nil
	}
	return nil, false
}

// matchingElements adapts each ordered match to the host's value and path
// types without separating its identity from its value.
func matchingElements(v any, pattern Path, rev values.Revision) []previewElement {
	matches := structure.Collect(structure.CollectionInput{
		Root: operationValue(v), Revision: rev, Pattern: workspacePath(pattern),
	})
	out := make([]previewElement, 0, matches.ItemCount())
	for i := range matches.ItemCount() {
		match, _ := matches.At(i)
		out = append(out, previewElement{value: operationLegacyValue(match.Value()), path: appPath(match.Path())})
	}
	return out
}
