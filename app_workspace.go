package main

import (
	"context"
	"strconv"
	"sync/atomic"

	"ofam.dev/o-json/subsystems/structure"
	"ofam.dev/o-json/subsystems/values"
	"ofam.dev/o-json/subsystems/workspace"
)

type paneSelection struct {
	pane string
	path Path
}

func paneRef(id string) values.Ref {
	if id == "" {
		return values.Ref{}
	}
	return values.Ref{Kind: "region", ID: id}
}

var sessionSequence atomic.Uint64

func newSessionRef() values.Ref {
	return values.Ref{Kind: "workspace", ID: strconv.FormatUint(sessionSequence.Add(1), 10)}
}

func bufferRef(b *Buffer) values.Ref { return b.Revision().Ref() }

func (a *App) sourceRevision(b *Buffer) values.Revision { return b.Revision() }

func workspacePath(path Path) values.Path {
	var out values.Path
	for _, part := range path {
		input := values.SegmentInput{Key: part.Key, Index: part.Index}
		switch {
		case part.Indexed:
			input.Kind = values.SegmentIndex
		case part.Array:
			input.Kind = values.SegmentWildcard
		default:
			input.Kind = values.SegmentKey
		}
		out = out.Child(values.NewSegment(input))
	}
	return out
}

func appPath(path values.Path) Path {
	out := make(Path, 0, path.Depth())
	for i := range path.Depth() {
		part, _ := path.At(i)
		idx, _ := part.Index()
		key, _ := part.Key()
		out = append(out, PathPart{
			Array: part.Kind() == values.SegmentWildcard, Indexed: part.Kind() == values.SegmentIndex, Key: key, Index: idx,
		})
	}
	return out
}

func (a *App) shapeIndex(b *Buffer) structure.ShapeIndex {
	u := a.bufUI(b)
	revision := a.sourceRevision(b)
	if !u.index.Revision().Equal(revision) {
		u.index = structure.Index(structure.StructureInput{Root: operationValue(b.Value), Revision: revision})
	}
	return u.index
}

func (a *App) selectStructure(path Path) {
	a.pendingSelection = &paneSelection{pane: nodeTree, path: path}
}

func (a *App) selectData(path Path) {
	a.curUI().focus = path
	a.pendingSelection = &paneSelection{pane: winNode(a.win), path: path}
}

func (a *App) workspaceFrame(focus string) workspace.PaneFrame {
	b := a.cur()
	source, revision := bufferRef(b), a.sourceRevision(b)
	data := paneRef(winNode(a.win))
	pair := values.PairScope{Structure: paneRef(nodeTree), Data: data, Source: source, Revision: revision}
	frame := workspace.PaneFrame{Focus: paneRef(focus), Companion: pair}
	frame.Assignments = append(frame.Assignments, workspace.PaneAssignment{Pane: pair.Structure, Source: source, Revision: revision})
	for i, w := range a.wins {
		b := a.buf(w.buf)
		frame.Assignments = append(frame.Assignments, workspace.PaneAssignment{
			Pane: paneRef(winNode(i)), Source: bufferRef(b), Revision: a.sourceRevision(b),
		})
	}
	frame.Change = workspace.SourceChange{Index: a.shapeIndex(b), Remap: a.committedRemap(b)}
	return frame
}

func (a *App) committedRemap(b *Buffer) []workspace.PathRemap {
	snapshot := a.workspace.Snapshot()
	old, ok := snapshot.Pair().Data()
	if !ok || old.Ref() != bufferRef(b) || old.Revision().Equal(b.Revision()) {
		return nil
	}
	if target, mapped := b.Remap(old.Path()); mapped {
		return []workspace.PathRemap{{From: old.Path(), To: target}}
	}
	return nil
}

func (a *App) selectionEvent(frame workspace.PaneFrame, pending *paneSelection) *values.SelectionEvent {
	if pending == nil {
		return nil
	}
	region := paneRef(pending.pane)
	scope := frame.Companion
	event := &values.SelectionEvent{Region: region}
	if region == scope.Structure {
		if pattern, ok := a.structureSourcePath(pending.path); ok {
			event.Location = values.NewLocation(scope.Source, scope.Revision, pattern)
		}
		return event
	}
	if path, ok := a.sourcePathForDisplay(a.cur(), pending.path); ok {
		event.Location = values.NewLocation(scope.Source, scope.Revision, workspacePath(path))
		event.Identity = values.NewRowIdentity(values.RowInput{Locations: []values.Location{event.Location}})
	}
	return event
}

func (a *App) reconcileWorkspace(focus string) {
	frame := a.workspaceFrame(focus)
	pending := a.pendingSelection
	a.pendingSelection = nil
	previous := a.workspace.Snapshot()
	b, u := a.cur(), a.curUI()
	if pending == nil && previous.Scope().Source != frame.Companion.Source {
		pending = a.seedSelection(u)
	}
	snapshot, _ := a.workspace.Dispatch(context.Background(), workspace.Input{
		Panes: &frame, Selection: a.selectionEvent(frame, pending),
	})
	if pending != nil || a.follow || previous.Scope().Source != frame.Companion.Source || !previous.Scope().Revision.Equal(frame.Companion.Revision) {
		a.applyPair(b, u, snapshot, pending)
	} else {
		u.cursor = min(max(u.cursor, 0), max(len(a.structRows(b))-1, 0))
	}
}

func (a *App) structureSourcePath(path Path) (values.Path, bool) {
	b := a.cur()
	u := a.uis[b.ID]
	pattern := workspacePath(path)
	if u == nil || u.previewChange == nil {
		return pattern, true
	}
	revision := b.Revision()
	index := structure.Index(structure.StructureInput{Root: u.previewChange.Value(), Revision: revision})
	var preferred values.Location
	if loc, ok := a.workspace.Snapshot().Pair().Data(); ok {
		if current, mapped := u.previewChange.Remap(loc.Path()); mapped {
			preferred = values.NewLocation(revision.Ref(), revision, current)
		}
	}
	location, match := index.Resolve(pattern, preferred)
	if match != values.MatchExact {
		return values.Path{}, false
	}
	source, ok := u.previewChange.InverseRemap(location.Path())
	return source.Wild(), ok
}

func (a *App) seedSelection(u *bufUI) *paneSelection {
	if path, ok := a.treePath(); a.focusID == nodeTree && ok && len(u.focus) == 0 {
		return &paneSelection{pane: nodeTree, path: path}
	}
	return &paneSelection{pane: winNode(a.win), path: u.focus}
}

func (a *App) applyPair(b *Buffer, u *bufUI, snapshot values.Snapshot, pending *paneSelection) {
	pair := snapshot.Pair()
	path, paired := pairedStructurePath(u, pair)
	if a.follow && !paired {
		u.focus = resolvePath(a.viewDisplay(b), u.focus)
		a.revealStructure(b, u, wildPath(u.focus))
		u.cursor = min(max(u.cursor, 0), max(len(a.structRows(b))-1, 0))
		return
	}
	if location, ok := pair.Data(); ok {
		if path, visible := a.visibleDataPath(b, appPath(location.Path())); visible {
			u.focus = path
		}
	}
	if paired && (pending == nil || pending.pane != nodeTree) {
		a.revealStructure(b, u, appPath(path))
	}
	u.cursor = min(max(u.cursor, 0), max(len(a.structRows(b))-1, 0))
}

func pairedStructurePath(u *bufUI, pair values.PairSelection) (values.Path, bool) {
	if u == nil || u.previewChange == nil {
		return pair.Schema()
	}
	location, ok := pair.Data()
	if !ok {
		return values.Path{}, false
	}
	path, mapped := u.previewChange.Remap(location.Path())
	return path.Wild(), mapped
}

func (a *App) revealStructure(b *Buffer, u *bufUI, target Path) {
	if root := a.schema(b); root != nil {
		a.openTo(u, root, target)
	}
	for i, row := range a.structRows(b) {
		if row.s.Path.String() == target.String() {
			u.cursor = i
			break
		}
	}
}

func (a *App) regionForWindow(w *window) values.Ref {
	for i, current := range a.wins {
		if w == current {
			return paneRef(winNode(i))
		}
	}
	return values.Ref{}
}

// dataFocus projects the paired reveal or this region's local cursor to its
// current display coordinate. Legacy commands use the active data focus.
func (a *App) dataFocus(w *window, b *Buffer) Path {
	var focus Path
	if u := a.uis[b.ID]; u != nil {
		focus = u.focus
	}
	if w == a.active() {
		return focus
	}
	snapshot := a.workspace.Snapshot()
	if region, ok := snapshot.Region(a.regionForWindow(w)); ok && region.Source() == bufferRef(b) {
		if loc, found := region.Cursor(); found {
			if path, visible := a.displayPathForSource(b, appPath(loc.Path())); visible {
				return path
			}
		}
	}
	return focus
}

func (a *App) paneMarked(id string) bool {
	snapshot := a.workspace.Snapshot()
	if id == nodeTree {
		_, paired := pairedStructurePath(a.uis[a.cur().ID], snapshot.Pair())
		return snapshot.Active().ID == id || paired
	}
	i := winIndex(id)
	if i < 0 || i >= len(a.wins) {
		return false
	}
	if snapshot.Active().ID == id {
		return true
	}
	pane := paneRef(id)
	if snapshot.Scope().Data != pane {
		return false
	}
	location, paired := snapshot.Pair().Data()
	if !paired {
		return false
	}
	_, visible := a.visibleDataPath(a.buf(a.wins[i].buf), appPath(location.Path()))
	return visible
}
