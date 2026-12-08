package main

import (
	"fmt"
	"strconv"

	"ofam.dev/o-json/subsystems/presentation"

	"ofam.dev/ochazuke/core"
	"ofam.dev/ochazuke/layout"
	"ofam.dev/ochazuke/ui"
	"ofam.dev/ochazuke/widgets/bindings"
	"ofam.dev/ochazuke/widgets/pathpicker"
)

// Frame and node IDs.
const (
	pageID     = "main"
	nodeTree   = "tree"
	nodePrompt = "prompt"
	modalPick  = "pick"
	modalFiles = "files"
	modalHelp  = "help"
	treeRatio  = 0.3
)

// The six data views (1-4 raw JSON views, 5 the declarative Reader/Timeline
// view, 6 Markdown).
const (
	viewTable    = 1
	viewNested   = 2
	viewPretty   = 3
	viewRaw      = 4
	viewReader   = 5
	viewMarkdown = 6
)

var viewNames = [...]string{"", "Table", "Nested", "Pretty", "Raw", "Timeline", "Markdown"}
var viewScopes = [...]string{"", "table", "nested", "pretty", "raw", "reader", scopeMarkdown}

func winNode(i int) string { return "win" + strconv.Itoa(i) }

// --- geometry ---------------------------------------------------------------------

type geom struct {
	w, bodyH, treeW int
	winW            [2]int
	focusID         string
}

func (a *App) geometry() geom {
	return a.geometryFor(a.w, a.h)
}

func (a *App) geometryFor(w, h int) geom {
	if w <= 0 || h <= 0 {
		w, h = 120, 32
	}
	body := h - 3
	if a.prompt != nil {
		body--
		if a.prompt.kind == "jq" {
			body -= 2
		}
	}
	g := geom{w: w, bodyH: max(body, 4), treeW: int(float64(w) * treeRatio)}
	data := w - g.treeW
	g.winW[0] = data
	if len(a.wins) > 1 {
		g.winW[0] = int(float64(data) * 0.5)
		g.winW[1] = data - g.winW[0]
	}
	return g
}

// rows is the inner height of a bordered body panel.
func (g geom) rows() int { return max(g.bodyH-2, 1) }

func (a *App) paneRows(g geom, focus Path) int {
	rows := g.rows()
	if len(focus) > 0 && a.trailPlacement != ui.TrailTitle && a.trailPlacement != ui.TrailOff {
		rows--
	}
	return max(rows, 1)
}

// --- view tree ----------------------------------------------------------------------

func (a *App) view(s core.State) ui.ViewNode {
	w, h := s.Width, s.Height
	if w <= 0 || h <= 0 {
		w, h = a.w, a.h
	}
	g := a.geometryFor(w, h)
	g.focusID = s.ActiveFrame().FocusID
	if g.focusID == "" {
		g.focusID = a.focusID
	}
	var wins []ui.ViewNode
	for i := range a.wins {
		wins = append(wins, a.windowNode(i, g))
	}
	right := wins[0]
	if len(wins) > 1 {
		right = ui.ViewNode{ID: "wins", Kind: ui.KindSplit, Ratio: 0.5, Props: map[string]any{"axis": "horizontal"}, Children: wins}
	}
	kids := []ui.ViewNode{a.titleLine(g), {ID: "body", Kind: ui.KindSplit, Ratio: treeRatio, Props: map[string]any{"axis": "horizontal"},
		Children: []ui.ViewNode{a.leftColumn(g), right}}}
	if p := a.prompt; p != nil {
		n := p.ed.View(nodePrompt)
		n.Title, n.Scope = p.label, "prompt"
		kids = append(kids, n)
		if p.kind == "jq" {
			kids = append(kids, a.chipLines(g)...)
		}
	}
	kids = append(kids, a.infoLine(s, g), a.statusLine(g))
	overlays := make([]ui.ViewNode, 0, len(s.Modals))
	for _, frame := range s.Modals {
		overlays = append(overlays, a.modalView(frame))
	}
	return presentation.Project(presentation.ProjectionInput{
		Page: ui.ViewNode{ID: "page", Kind: ui.KindVStack, Scope: "page", Children: kids}, Overlays: overlays,
	})
}

func (a *App) treePanel(g geom) ui.ViewNode {
	b := a.cur()
	u := a.viewBufferUI(b)
	rows := a.visibleStructureRows(b, u)
	sel := map[string]bool{}
	for _, p := range u.sel {
		sel[p.String()] = true
	}
	var nodes []any
	if root := a.viewSchema(b); root != nil {
		nodes = []any{a.schemaNode(root, 0, u, sel)}
	}
	title := "Structure"
	if len(u.sel) > 0 {
		title += fmt.Sprintf(" · %d selected", len(u.sel))
	}
	tree := ui.ViewNode{ID: nodeTree, Kind: ui.KindTree, Focusable: true, Scope: scopeTree,
		Facts: paneFacts(a.valueFacts(b, u.focus, nil), "structure", true),
		Props: map[string]any{"nodes": nodes}}
	if len(rows) > 0 {
		row := min(max(u.cursor, 0), len(rows)-1)
		if g.focusID == nodeTree || a.paneMarked(nodeTree) {
			tree.Props["selected"] = row
		}
		presentation.NewTrail(viewLocation(a.sourceRevision(b), rows[row].s.Path)).Apply(&tree)
	}
	return framedPane(tree, title)
}

func fillBox() layout.Constraints { return layout.Constraints{Flex: 1} }

func (a *App) schemaNode(s *Schema, d int, u *bufUI, sel map[string]bool) map[string]any {
	name := s.Name
	if d == 0 {
		name = "$"
	}
	label := name + "  " + s.Type
	n := map[string]any{"label": label}
	if s.Total > 0 && s.Count < s.Total {
		n["badge"] = fmt.Sprintf("%d%%", s.Count*100/s.Total)
	} else if s.Type == "array" {
		n["badge"] = fmt.Sprintf("×%d", s.Count)
	}
	a.decorateSchema(n, s)
	if sel[s.Path.String()] {
		n["label"], n["tone"] = "● "+label, "match"
	}
	if len(s.Children) > 0 {
		open := u.schemaOpen(s, d)
		n["expanded"] = open
		kids := []any{map[string]any{"label": ""}}
		if open {
			kids = kids[:0]
			for _, c := range s.Children {
				kids = append(kids, a.schemaNode(c, d+1, u, sel))
			}
		}
		n["children"] = kids
	}
	return n
}

// windowNode is one data window: a bordered panel holding the active view.
func (a *App) windowNode(i int, g geom) ui.ViewNode {
	w := a.wins[i]
	b := a.buf(w.buf)
	id := winNode(i)
	inner := paneWidth(g, i)
	title := fmt.Sprintf("%d %s · %s", w.view, viewNames[w.view], bufName(b))
	focus := a.dataFocus(w, b)
	rows := a.paneRows(g, focus)
	focused := g.focusID == id
	marked := focused || a.paneMarked(id)
	var body ui.ViewNode
	var extra string
	switch w.view {
	case viewTable:
		body, extra = a.tableNode(w, b, id, inner, focus, focused, marked)
	case viewNested:
		body, extra = a.nestedNode(w, b, id, focus, marked)
	case viewPretty:
		body, extra = a.prettyNode(w, b, id, inner, rows, focus, focused, marked)
		if w.kv {
			title = fmt.Sprintf("%d KV · %s", w.view, bufName(b))
		}
	case viewRaw:
		scope := "whole document"
		if w.sub {
			scope = "subtree"
		}
		format := "as typed"
		if w.format != "" {
			format = w.format
		}
		title = fmt.Sprintf("4 Raw · %s · %s · %s", bufName(b), scope, format)
		body = textLine("no text", "muted")
		if w.ed != nil {
			body = w.ed.View(id)
			if len(w.rawFolds) > 0 {
				folded, cur := foldRawView(w.ed.Value(), w.ed.Cursor(), w.rawFolds)
				body.Props["value"] = folded
				body.Props["cursor"] = cur
				body.CacheKey = 0 // folded display overrides raw cache key
				title += fmt.Sprintf(" · %d folded", len(w.rawFolds))
			}
		}
		body.ID, body.Box = id, fillBox()
	case viewReader:
		body, title = a.readerNode(w, b, id, inner, rows, focused)
	case viewMarkdown:
		body, title = a.markdownNode(w, b, id, rows)
	}
	body.Facts = a.valueFacts(b, focus, body.Facts)
	presentation.NewTrail(viewLocation(a.sourceRevision(b), focus)).Apply(&body)
	title += extra
	body.Focusable, body.Scope, body.Facts = true, viewScopes[w.view], paneFacts(body.Facts, "data", i == a.win)
	return framedPane(body, title)
}

// The focused widget draws its own chrome. Ochazuke uses its ancestor
// chrome role when a separate panel contains the focusable widget.
func framedPane(node ui.ViewNode, title string) ui.ViewNode {
	node.Border, node.Title, node.Box = true, title, fillBox()
	node.Padding = [4]int{0, 1, 0, 1}
	return node
}

func paneWidth(g geom, index int) int { return max(g.winW[min(index, 1)]-4, 1) }

func bufName(b *Buffer) string {
	if b.Name == "" {
		return "[No Name]"
	}
	return b.Name
}

func absInt(n int) int { return max(n, -n) }

// --- modals -----------------------------------------------------------------------------

func (a *App) modalView(f core.Frame) ui.ViewNode {
	switch m := f.Data.(type) {
	case *pickModal:
		model := *m.m
		return ui.ViewNode{ID: "pick.overlay", Kind: ui.KindOverlay, Scope: "pick", Title: m.m.Title + " · " + string(m.m.MatchMode),
			Props:    map[string]any{"widthPct": 70, "heightPct": 70},
			Children: []ui.ViewNode{model.View(modalPick), textLine("enter runs · esc closes · tab match mode · ↑↓ move", "muted")}}
	case *pathpicker.Model:
		model := *m
		return ui.ViewNode{ID: "files.overlay", Kind: ui.KindOverlay, Scope: "files", Title: "Choose a " + string(m.Mode) + " · " + string(m.MatchMode),
			Props:    map[string]any{"widthPct": 90, "heightPct": 80},
			Children: []ui.ViewNode{model.View(modalFiles), textLine("enter opens · ctrl+s uses this folder · ← parent · ctrl+t dotfiles · esc closes", "muted")}}
	case *bindings.Help:
		tree := m.Tree.Copy()
		help := *m
		help.Tree = &tree
		return a.helpView(f, &help)
	}
	return ui.ViewNode{ID: f.ID + ".overlay", Kind: ui.KindOverlay, Children: []ui.ViewNode{textLine(f.ID, "muted")}}
}
