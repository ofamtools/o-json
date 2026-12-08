package main

import (
	"fmt"
	"slices"

	"ofam.dev/o-json/subsystems/presentation"
	"ofam.dev/o-json/subsystems/values"
	"ofam.dev/ochazuke/ui"
)

type previewElement struct {
	value any
	path  Path
}

type treePreview struct {
	elements []previewElement
	pattern  Path
}

// deepTreePreview keeps each match attached to its concrete document path.
func (a *App) deepTreePreview(b *Buffer) (treePreview, bool) {
	if a.focusScope() != scopeTree || b.ID != a.cur().ID {
		return treePreview{}, false
	}
	target, ok := a.viewTreePath(b)
	if !ok {
		return treePreview{}, false
	}
	v := a.viewDisplay(b)
	_, pattern, deep := deepArrayFor(InferSchema(v), target)
	if !deep {
		return treePreview{}, false
	}
	return treePreview{elements: matchingElements(v, pattern, a.sourceRevision(b)), pattern: pattern}, true
}

type nestedProjection struct {
	paths      []Path
	identities []values.RowIdentity
	nodes      []any
	itemCount  int
}

func (p nestedProjection) pathAt(row int) (Path, bool) {
	if row < 0 || row >= len(p.paths) || !p.identities[row].HasSource() {
		return nil, false
	}
	return slices.Clone(p.paths[row]), true
}

func (p nestedProjection) rowFor(target values.Location, present, descendants bool) (int, values.MatchKind) {
	sel := presentation.NewSelection(presentation.SelectionInput{
		Rows: p.identities, Target: target, Present: present, Descendants: descendants,
	})
	return sel.Match()
}

func (p *nestedProjection) addRow(path Path, source values.Revision, real bool) {
	var locations []values.Location
	if real {
		locations = []values.Location{viewLocation(source, path)}
	}
	p.paths = append(p.paths, path)
	p.identities = append(p.identities, values.NewRowIdentity(values.RowInput{Locations: locations}))
}

func (a *App) nestedProject(w *window, b *Buffer) (nestedProjection, bool) {
	if preview, ok := a.deepTreePreview(b); ok {
		return a.projectDeepTree(w, a.sourceRevision(b), preview), true
	}
	p := nestedProjection{}
	p.nodes = []any{a.walkNested(&p, w, a.sourceRevision(b), a.viewDisplay(b), Path{}, "$", 0)}
	return p, false
}

func (a *App) projectDeepTree(w *window, source values.Revision, preview treePreview) nestedProjection {
	var p nestedProjection
	p.addRow(nil, source, false)
	children := make([]any, 0, len(preview.elements))
	for _, element := range preview.elements {
		children = append(children, a.walkNested(&p, w, source, element.value, element.path, element.path.String(), 1))
	}
	p.itemCount = len(children)
	label := fmt.Sprintf("%s [%d]", preview.pattern, p.itemCount)
	p.nodes = []any{map[string]any{"label": label, "children": children, "expanded": true}}
	return p
}

func (a *App) walkNested(p *nestedProjection, w *window, source values.Revision, v any, path Path, name string, depth int) map[string]any {
	p.addRow(path, source, true)
	node := map[string]any{"label": name + nodeSummary(v), "tone": valueTone(v)}
	for range a.decorateNested(node, v) {
		p.addRow(path, source, false) // decoration belongs to its containing value
	}
	if childCount(v) == 0 {
		return node
	}
	open := w.nestedOpen(path.String(), depth)
	children := []any{map[string]any{"label": ""}}
	if open {
		children = children[:0]
		eachChild(v, func(part PathPart, label string, value any) {
			children = append(children, a.walkNested(p, w, source, value, pathJoin(path, part), label, depth+1))
		})
	}
	node["expanded"], node["children"], node["tone"] = open, children, "text"
	return node
}

// nestedPathAt resolves only real rows, in the exact rendered row order.
func (a *App) nestedPathAt(w *window, b *Buffer, row int) (Path, bool) {
	p, _ := a.nestedProject(w, b)
	return p.pathAt(row)
}

// nestedRowFor maps a concrete source path to a visible reveal.
func (a *App) nestedRowFor(w *window, b *Buffer, focus Path) (row int, found, fallback bool) {
	p, preview := a.nestedProject(w, b)
	row, match := p.rowFor(viewLocation(a.sourceRevision(b), focus), true, preview)
	return row, match != values.MatchAbsent, match == values.MatchAncestor || match == values.MatchDescendant
}

// nestedRows is the ordinary document tree used by the Nested reducer.
func (a *App) nestedRows(w *window, v any) ([]Path, []any) {
	var p nestedProjection
	p.nodes = []any{a.walkNested(&p, w, values.Revision{}, v, Path{}, "$", 0)}
	return p.paths, p.nodes
}

// nestedCursor is the row of the deepest visible ancestor of the focus.
func (a *App) nestedCursor(w *window, b *Buffer, rows []Path) int {
	focus := a.dataFocus(w, b)
	best, depth := 0, -1
	for i, p := range rows {
		if len(p) > depth && pathHasPrefix(focus, p) {
			best, depth = i, len(p)
		}
	}
	return best
}

func (a *App) nestedNode(w *window, b *Buffer, id string, focus Path, marked bool) (ui.ViewNode, string) {
	tree, preview := a.nestedProject(w, b)
	row, match := tree.rowFor(viewLocation(a.sourceRevision(b), focus), marked, preview)
	node := ui.ViewNode{ID: id, Kind: ui.KindTree, Props: map[string]any{"nodes": tree.nodes}}
	if match != values.MatchAbsent {
		node.Props["selected"] = row
	}
	extra := ""
	if preview {
		extra = fmt.Sprintf(" · %d items", tree.itemCount)
	} else if w.anchor >= 0 && match != values.MatchAbsent {
		extra = fmt.Sprintf(" · VISUAL %d rows (h folds, l unfolds)", absInt(row-w.anchor)+1)
	}
	return node, extra
}
