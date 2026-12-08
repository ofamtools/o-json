package main

import (
	"fmt"
	"strings"

	"ofam.dev/ochazuke/config"
	"ofam.dev/ochazuke/core"
	"ofam.dev/ochazuke/layout"
	"ofam.dev/ochazuke/traits"
	"ofam.dev/ochazuke/ui"
)

// The Documents pane lists the documents of the current buffer (Buffer.Docs:
// the whole value, each JSONL record, each value found in text, and the JSON
// and Markdown held in their strings) top left, above Structure. Its rows,
// icons, tones and title come from the buffer's documents and the
// documents.* settings; what selecting a row does is documents.scope.

// nodeDocs is the Documents pane's node; scopeDocs its binding scope.
const (
	nodeDocs  = "docs"
	scopeDocs = "documents"
)

// docSettings are the documents.*, input.extract and nested.* settings.
type docSettings struct {
	pane    string // auto, text, always, off
	focus   bool   // focus the pane on open when it is shown
	height  int    // rows, 0 = auto
	tree    bool   // nested documents as children
	scope   string // all, buffer
	save    string // new, splice
	extract string // auto, always, off
	keep    bool   // keep {} and [] found in text (documents.skipEmpty off)
	labels  []string
	icons   map[string]string
	tones   map[string]string
	views   map[string]int
	nested  EmbeddedOptions
}

// docsState is the pane's interface state: the settings, a live show/hide
// override (documents.toggle), and per buffer the selected document, the
// scroll offset and the folded rows. Buffers opened from a document remember
// it, so the pane keeps listing their source's documents.
type docsState struct {
	set     docSettings
	notes   []string
	toggled *bool
	sel     map[int]int
	off     map[int]int
	closed  map[int]map[int]bool
	from    map[int]docRef // buffer opened from a document -> that document
	opened  map[docRef]int // document -> the buffer opened from it
}

// docRef names one document of one buffer.
type docRef struct{ buf, doc int }

func newDocsState(set *config.Settings) *docsState {
	ds := &docsState{sel: map[int]int{}, off: map[int]int{}, closed: map[int]map[int]bool{}, from: map[int]docRef{}, opened: map[docRef]int{}}
	ds.set, ds.notes = readDocSettings(set)
	return ds
}

// oneOf reads a string setting that must be one of values; anything else is
// a note and the first value.
func oneOf(set *config.Settings, key string, notes *[]string, values ...string) string {
	v := set.String(key, values[0])
	for _, ok := range values {
		if v == ok {
			return v
		}
	}
	*notes = append(*notes, fmt.Sprintf("settings: %s must be %s", key, strings.Join(values, ", ")))
	return values[0]
}

// stringMap reads a settings map of strings (kind -> icon or tone).
func stringMap(set *config.Settings, key string) map[string]string {
	out := map[string]string{}
	raw, _ := set.Raw(key)
	if m, ok := raw.(map[string]any); ok {
		for k, v := range m {
			if s, ok := v.(string); ok {
				out[k] = s
			}
		}
	}
	return out
}

func readDocSettings(set *config.Settings) (docSettings, []string) {
	var notes []string
	ds := docSettings{
		pane:    oneOf(set, "documents.pane", &notes, "auto", "text", "always", "off"),
		focus:   set.Bool("documents.focus", true),
		tree:    set.Bool("documents.tree", true),
		scope:   oneOf(set, "documents.scope", &notes, "all", "buffer"),
		save:    oneOf(set, "documents.save", &notes, "new", "splice"),
		extract: oneOf(set, "input.extract", &notes, ExtractAuto, ExtractAlways, ExtractOff),
		keep:    !set.Bool("documents.skipEmpty", true),
		labels:  set.Strings("documents.label", DefaultDocLabels),
		icons:   stringMap(set, "documents.icons"),
		tones:   stringMap(set, "documents.tones"),
		views:   map[string]int{},
		nested:  DefaultEmbeddedOptions(),
	}
	if raw, _ := set.Raw("documents.height"); raw != "auto" {
		if n, ok := intArg(raw); ok && n > 0 {
			ds.height = n
		} else {
			notes = append(notes, "settings: documents.height must be auto or a number of rows")
		}
	}
	if raw, _ := set.Raw("documents.views"); raw != nil {
		m, _ := raw.(map[string]any)
		for k, v := range m {
			if n, ok := intArg(v); ok {
				ds.views[k] = n
			}
		}
	}
	ds.nested.JSON = oneOf(set, "nested.json", &notes, "on", "off") == "on"
	ds.nested.Markdown = oneOf(set, "nested.markdown", &notes, "heuristic", "off") == "heuristic"
	ds.nested.Depth = set.Int("nested.depth", ds.nested.Depth)
	ds.nested.MaxBytes = set.Int("nested.maxBytes", ds.nested.MaxBytes)
	return ds, notes
}

// scanOptions are the ScanOptions a buffer parses with. Nested documents are
// only scanned when a pane can show them.
func (ds docSettings) scanOptions() ScanOptions {
	o := ScanOptions{Extract: ds.extract, KeepEmpty: ds.keep, Labels: ds.labels}
	if ds.pane != "off" && ds.tree && (ds.nested.JSON || ds.nested.Markdown) {
		o.Nested = NestedScanner(ds.nested)
	}
	return o
}

// adoptDocs parses b again with the documents settings (b was read with the
// zero ScanOptions) and tells Save what documents.save says.
func (a *App) adoptDocs(b *Buffer) {
	b.adoptScan(a.docs.set.scanOptions(), a.docs.set.save)
	if u := a.uis[b.ID]; u != nil {
		a.touch(b)
	}
}

// openFocus focuses the Documents pane on open when it is shown and
// documents.focus is on.
func (a *App) openFocus() {
	if a.docs.set.focus && a.docsShown() {
		a.focusID = nodeDocs
	}
}

// docSource is the buffer whose documents the pane lists: the current one,
// or the buffer a document buffer was opened from.
func (a *App) docSource() *Buffer {
	b := a.cur()
	if r, ok := a.docs.from[b.ID]; ok {
		for _, x := range a.ring.List() {
			if x.ID == r.buf {
				return x
			}
		}
	}
	return b
}

// topDocs counts the top-level documents.
func topDocs(docs []Document) int {
	n := 0
	for _, d := range docs {
		if d.Parent < 0 {
			n++
		}
	}
	return n
}

// docsShown is whether the pane is drawn: documents.toggle's override, else
// documents.pane over the source buffer's documents.
func (a *App) docsShown() bool {
	if a.docs.toggled != nil {
		return *a.docs.toggled
	}
	b := a.docSource()
	switch a.docs.set.pane {
	case "off":
		return false
	case "always":
		return true
	case "text":
		return b.Extracted
	}
	return b.Extracted || topDocs(b.Docs) > 1
}

// docRow is one drawn row: a document and its depth in the tree.
type docRow struct{ doc, depth int }

// docRows are the visible rows in pre-order: nested documents under their
// parent unless documents.tree is off or the parent is folded.
func (a *App) docRows(b *Buffer) []docRow {
	closed := a.docs.closed[b.ID]
	depth := make([]int, len(b.Docs))
	hidden := make([]bool, len(b.Docs))
	var rows []docRow
	for i, d := range b.Docs {
		if p := d.Parent; p >= 0 && p < i {
			if !a.docs.set.tree || hidden[p] || closed[p] {
				hidden[i] = true
				continue
			}
			depth[i] = depth[p] + 1
		}
		rows = append(rows, docRow{i, depth[i]})
	}
	return rows
}

// docKids counts each document's children shown in the tree.
func (a *App) docKids(b *Buffer) []int {
	kids := make([]int, len(b.Docs))
	if !a.docs.set.tree {
		return kids
	}
	for _, d := range b.Docs {
		if d.Parent >= 0 && d.Parent < len(kids) {
			kids[d.Parent]++
		}
	}
	return kids
}

// selRow is the row of the selected document, or of its nearest shown
// ancestor when it is folded away.
func (a *App) selRow(b *Buffer, rows []docRow) int {
	want := a.docs.sel[b.ID]
	for want >= 0 && want < len(b.Docs) {
		for i, r := range rows {
			if r.doc == want {
				return i
			}
		}
		want = b.Docs[want].Parent
	}
	return 0
}

// docPath is where a document's value is in the buffer's data: $ or $[k]
// for a top-level document, its string's path below its parent for a nested
// one, and the containing string's path when the document lies inside a
// string (JSON in Markdown, JSON in a JSON string).
func docPath(b *Buffer, i int) Path {
	d := b.Docs[i]
	if d.Parent < 0 {
		top, k := 0, 0
		for j, x := range b.Docs {
			if x.Parent < 0 {
				if j < i {
					k++
				}
				top++
			}
		}
		if arr, ok := b.Value.([]any); ok && len(arr) == top && (top > 1 || b.JSONL) {
			return Path{pathIdx(k)}
		}
		return Path{}
	}
	base := docPath(b, d.Parent)
	if b.Docs[d.Parent].Parent >= 0 || d.Path == "" {
		return base
	}
	rel, err := ParsePath(d.Path)
	if err != nil {
		return base
	}
	return pathJoin(base, rel...)
}

// docsHeight is the pane's height with its border: documents.height, or the
// rows plus the blank line and border, at most a third of the body.
func (a *App) docsHeight(g geom, rows int) int {
	h := a.docs.set.height
	if h == 0 {
		h = min(rows+3, max(g.bodyH/3, 4))
	}
	return min(max(h, 4), max(g.bodyH-4, 4))
}

// leftColumn is the Structure panel, with the Documents panel above it when
// the pane is shown.
func (a *App) leftColumn(g geom) ui.ViewNode {
	tree := a.treePanel(g)
	if !a.docsShown() {
		return tree
	}
	b := a.docSource()
	rows := a.docRows(b)
	h := a.docsHeight(g, len(rows))
	docs := a.docsPanel(b, rows, h-3)
	docs.Box = layout.Constraints{FixedH: h}
	return ui.ViewNode{ID: "left", Kind: ui.KindVStack, Box: fillBox(), Children: []ui.ViewNode{docs, tree}}
}

// docsTitle says what was found: "Documents · 1 found · text",
// "Documents · 3 records · JSONL".
func docsTitle(b *Buffer) string {
	n := topDocs(b.Docs)
	origin := ""
	for _, d := range b.Docs {
		if d.Parent < 0 {
			origin = d.Origin
			break
		}
	}
	switch origin {
	case OriginEmbedded:
		return fmt.Sprintf("Documents · %d found · text", n)
	case OriginRecord:
		return "Documents · " + plural(n, "record") + " · JSONL"
	case "":
		return "Documents · none"
	}
	return "Documents · " + plural(n, "document") + " · JSON"
}

// docsPanel draws the list over the visible rows only: the top-level
// documents whose rows meet the window, each with its subtree, so a long
// JSONL stays fast. A blank line comes before the top-level entries.
func (a *App) docsPanel(b *Buffer, rows []docRow, listH int) ui.ViewNode {
	listH = max(listH, 1)
	cur := a.selRow(b, rows)
	viewport := a.documentViewport(b, rows, listH)
	off := viewport.Offset
	start, end := off, min(off+listH, len(rows))
	for start > 0 && rows[start].depth > 0 {
		start--
	}
	for end < len(rows) && rows[end].depth > 0 {
		end++
	}
	facts := map[string]any{"count": topDocs(b.Docs), "origin": "", "kind": "", "embedded": ""}
	if cur < len(rows) {
		d := b.Docs[rows[cur].doc]
		facts["origin"], facts["kind"] = d.Origin, d.Kind
		if d.Kind == DocMarkdown || d.Kind == DocJSON {
			facts["embedded"] = d.Kind
		}
	}
	var nodes []any
	if len(rows) > 0 {
		nodes = a.docNodes(b, rows[start:end], a.docKids(b))
	} else {
		nodes = []any{map[string]any{"label": "no documents found", "tone": "muted"}}
	}
	list := ui.ViewNode{ID: nodeDocs, Kind: ui.KindTree, Focusable: true, Scope: scopeDocs, Facts: paneFacts(facts, "documents", true), Box: fillBox(),
		Props:   map[string]any{"nodes": nodes, "selected": max(cur-start, 0), "offset": off - start, "guides": false},
		Traits:  []string{traits.TraitNav, traits.TraitScroll, traits.TraitFilter, traits.TraitSelect, traits.TraitFold},
		Padding: [4]int{1, 0, 0, 0}}
	// The blank line is the list node's own top padding, not a node above
	// it: the pane's node then starts on the panel's first row like the
	// other panes, so ochazuke's row-then-column focus order keeps
	// Documents before the data window.
	return ui.ViewNode{Kind: ui.KindPanel, Border: true, Title: docsTitle(b), Children: []ui.ViewNode{list}}
}

// docNodes nests rows (whole subtrees, in pre-order) into tree nodes.
func (a *App) docNodes(b *Buffer, rows []docRow, kids []int) []any {
	closed := a.docs.closed[b.ID]
	var build func(i, depth int) ([]any, int)
	build = func(i, depth int) ([]any, int) {
		var out []any
		for i < len(rows) && rows[i].depth >= depth {
			r := rows[i]
			n := a.docNode(b, b.Docs[r.doc])
			i++
			if k := kids[r.doc]; k > 0 {
				var ch []any
				if !closed[r.doc] {
					ch, i = build(i, r.depth+1)
				}
				n["expanded"] = len(ch) > 0
				if len(ch) == 0 {
					ch = []any{map[string]any{"label": ""}}
				}
				n["children"] = ch
			}
			out = append(out, n)
		}
		return out, i
	}
	out, _ := build(0, rows[0].depth)
	return out
}

// docNode is one row: the kind's icon and tone from documents.icons and
// documents.tones, the label, and a dimmed badge with where it was found.
func (a *App) docNode(b *Buffer, d Document) map[string]any {
	icon := a.docs.set.icons[d.Kind]
	if icon == "" {
		icon = "·"
	}
	label, badge := d.Label, fmt.Sprintf("L%d", d.Line)
	switch {
	case d.Parent >= 0 && d.Path != "":
		label = strings.TrimPrefix(strings.TrimPrefix(d.Path, "$"), ".")
		if d.Label != "" && d.Kind == DocMarkdown {
			label += " · " + d.Label
		}
		badge = ""
		if s, ok := d.Value.(string); ok {
			badge = plural(strings.Count(strings.TrimRight(s, "\n"), "\n")+1, "line")
		} else if d.Kind == DocJSON {
			badge = "parsed"
		}
	case d.Origin == OriginWhole:
		badge = ""
	}
	if d.Fence != "" {
		badge = strings.TrimSpace(badge + " ```" + d.Fence)
	}
	n := map[string]any{"label": icon + " " + clipLabel(label)}
	if badge != "" {
		n["badge"] = badge
	}
	if t := a.docs.set.tones[d.Kind]; t != "" {
		n["tone"] = t
	}
	return n
}

func (a *App) documentViewport(b *Buffer, rows []docRow, height int) traits.ViewportState {
	cursor := a.selRow(b, rows)
	state := traits.ViewportState{Cursor: cursor, Offset: a.docs.off[b.ID], Total: len(rows), Height: max(height, 1)}
	return traits.ViewportReveal(state, traits.ViewportConfig{}, cursor)
}

func (a *App) revealDocument(b *Buffer) {
	rows := a.docRows(b)
	a.docs.off[b.ID] = a.documentViewport(b, rows, a.docsListRows(rows)).Offset
}

// docsMotion moves the selection in the pane (j/k, gg/G, counts, pages);
// h folds a row or goes to its parent, l unfolds it or goes to its first
// child, as in the Structure tree.
func (a *App) docsMotion(s core.State, c core.Command) (core.State, []core.Effect) {
	b := a.docSource()
	rows := a.docRows(b)
	if len(rows) == 0 {
		return s, nil
	}
	cur := a.selRow(b, rows)
	doc := rows[cur].doc
	kids := a.docKids(b)
	closed := a.docs.closed[b.ID]
	if closed == nil {
		closed = map[int]bool{}
		a.docs.closed[b.ID] = closed
	}
	switch c.ID {
	case "motion.left":
		if kids[doc] > 0 && !closed[doc] {
			closed[doc] = true
			return s, nil
		}
		if p := b.Docs[doc].Parent; p >= 0 {
			a.selectDoc(b, p)
		}
		return s, nil
	case "motion.right":
		if kids[doc] > 0 && closed[doc] {
			delete(closed, doc)
			return s, nil
		}
		if kids[doc] > 0 && cur+1 < len(rows) {
			a.selectDoc(b, rows[cur+1].doc)
		}
		return s, nil
	}
	if c.Count > 0 && (c.ID == "motion.top" || c.ID == "motion.bottom") {
		a.selectDoc(b, rows[min(c.Count-1, len(rows)-1)].doc)
		return s, nil
	}
	state := a.documentViewport(b, rows, a.docsListRows(rows))
	next, _, handled := traits.ViewportStep(state, traits.ViewportConfig{}, c)
	if handled {
		a.docs.off[b.ID] = next.Offset
		a.selectDoc(b, rows[next.Cursor].doc)
	}
	return s, nil
}

// docsListRows is the pane's list height, for page motions.
func (a *App) docsListRows(rows []docRow) int {
	return a.docsHeight(a.geometry(), len(rows)) - 3
}
