package workspace

import (
	"slices"
	"strings"

	"ofam.dev/o-json/subsystems/values"
)

type Session struct {
	panes     map[values.Ref]PaneAssignment
	pairs     map[[2]values.Ref]*LocationPair
	viewports map[values.Ref]*Viewport
	locals    map[values.Ref]values.Location
	active    [2]values.Ref
	scope     values.PairScope
	focus     values.Ref
	register  values.Register
	snapshot  values.Snapshot
}

func NewSession(seed SessionSeed) *Session {
	s := &Session{
		panes: make(map[values.Ref]PaneAssignment), pairs: make(map[[2]values.Ref]*LocationPair),
		viewports: make(map[values.Ref]*Viewport), locals: make(map[values.Ref]values.Location),
	}
	for _, assignment := range seed.Panes {
		s.assign(assignment)
	}
	s.publish()
	return s
}

func (s *Session) Snapshot() values.Snapshot { return s.snapshot }

func (s *Session) Apply(input Input) (values.Snapshot, error) {
	if input.Panes != nil {
		s.acceptFrame(*input.Panes)
	}
	if event := input.Selection; event != nil {
		if event.Region == s.scope.Structure {
			s.selectFromStructure(*event)
		} else {
			s.selectFromData(*event)
		}
	}
	if input.Register != nil {
		s.register = *input.Register
	}
	s.publish()
	return s.Snapshot(), nil
}

func (s *Session) Assign(assignment PaneAssignment) {
	s.assign(assignment)
	s.publish()
}

func (s *Session) assign(assignment PaneAssignment) {
	if old, ok := s.panes[assignment.Pane]; ok && old.Source != assignment.Source {
		s.unassign(assignment.Pane)
	}
	s.panes[assignment.Pane] = assignment
	if s.viewports[assignment.Pane] == nil {
		s.viewports[assignment.Pane] = NewViewport(assignment.Pane)
	}
}

func (s *Session) Unassign(pane values.Ref) {
	s.unassign(pane)
	s.publish()
}

func (s *Session) unassign(pane values.Ref) {
	delete(s.panes, pane)
	delete(s.locals, pane)
	delete(s.viewports, pane)
	for key, pair := range s.pairs {
		if key[0] == pane || key[1] == pane {
			pair.Clear()
			delete(s.pairs, key)
		}
	}
	if s.active[0] == pane || s.active[1] == pane {
		s.active, s.scope = [2]values.Ref{}, values.PairScope{}
	}
}

func (s *Session) FromStructure(event values.SelectionEvent) {
	s.selectFromStructure(event)
	s.publish()
}

func (s *Session) selectFromStructure(event values.SelectionEvent) {
	s.remember(event.Region, event.Location)
	if pair := s.pairs[s.active]; pair != nil {
		pair.FromStructure(event)
	}
}

func (s *Session) FromData(event values.SelectionEvent) {
	s.selectFromData(event)
	s.publish()
}

func (s *Session) selectFromData(event values.SelectionEvent) {
	if loc, ok := exactLocation(event); ok {
		s.remember(event.Region, loc)
	}
	if pair := s.pairs[s.active]; pair != nil && event.Region == s.scope.Data {
		pair.FromData(event)
	}
}

func (s *Session) remember(pane values.Ref, loc values.Location) {
	if a, ok := s.panes[pane]; ok && a.Source == loc.Ref() && a.Revision.Equal(loc.Revision()) {
		s.locals[pane] = loc
	}
}

func (s *Session) acceptFrame(frame PaneFrame) {
	s.focus = frame.Focus
	seen := make(map[values.Ref]bool, len(frame.Assignments))
	for _, a := range frame.Assignments {
		seen[a.Pane] = true
		s.assign(a)
		s.rebaseCursor(a, frame.Change)
	}
	for pane := range s.panes {
		if !seen[pane] {
			s.unassign(pane)
		}
	}
	s.selectCompanion(frame.Companion, frame.Change)
}

func (s *Session) rebaseCursor(assignment PaneAssignment, change SourceChange) {
	old, ok := s.locals[assignment.Pane]
	if !ok || old.Revision().Equal(assignment.Revision) {
		return
	}
	path, survives := remapPath(old.Path(), change.Remap)
	if survives {
		s.locals[assignment.Pane] = values.NewLocation(assignment.Source, assignment.Revision, path)
	} else {
		delete(s.locals, assignment.Pane)
	}
}

func (s *Session) selectCompanion(scope values.PairScope, change SourceChange) {
	if !s.matches(scope.Structure, scope) || !s.matches(scope.Data, scope) {
		s.active, s.scope = [2]values.Ref{}, values.PairScope{}
		return
	}
	key := [2]values.Ref{scope.Structure, scope.Data}
	pair := s.pairs[key]
	if pair == nil {
		pair = NewLocationPair(scope, change.Index)
		s.pairs[key] = pair
		s.inheritPair(pair, scope)
	} else if !scope.Revision.Equal(pair.revision()) {
		pair.Rebase(change)
	}
	s.active, s.scope = key, scope
}

func (s *Session) matches(pane values.Ref, scope values.PairScope) bool {
	a, ok := s.panes[pane]
	return ok && a.Source == scope.Source && a.Revision.Equal(scope.Revision)
}

func (s *Session) inheritPair(pair *LocationPair, scope values.PairScope) {
	// Transfer a concrete selection through focus handoffs between regions
	// on the same source. A newly attached region on another source starts
	// with its own selection.
	if previous := s.pairs[s.active]; previous != nil {
		if data, ok := previous.Selection().Data(); ok && data.Ref() == scope.Source &&
			data.Revision().Equal(scope.Revision) {
			pair.FromData(values.SelectionEvent{Region: scope.Data, Identity: sourceRow(data)})
			return
		}
	}
	if data, ok := s.locals[scope.Data]; ok {
		pair.FromData(values.SelectionEvent{Region: scope.Data, Identity: sourceRow(data)})
	}
}

func (s *Session) publish() {
	var selection values.PairSelection
	if pair := s.pairs[s.active]; pair != nil {
		selection = pair.Selection()
	}
	s.reveal(selection)
	regions := make([]values.RegionData, 0, len(s.panes))
	for pane, assignment := range s.panes {
		cursor, hasCursor := s.locals[pane]
		target, hasReveal := s.viewports[pane].Target()
		regions = append(regions, values.RegionData{
			Pane: pane, Source: assignment.Source, Revision: assignment.Revision,
			Cursor: cursor, HasCursor: hasCursor, Reveal: target, HasReveal: hasReveal,
		})
	}
	slices.SortFunc(regions, func(a, b values.RegionData) int { return strings.Compare(a.Pane.ID, b.Pane.ID) })
	s.snapshot = values.NewSnapshot(values.SnapshotData{
		Active: s.focus, Scope: s.scope, Pair: selection, Regions: regions,
		Version: s.snapshot.Version() + 1, Register: s.register,
	})
}

func (s *Session) reveal(selection values.PairSelection) {
	for _, viewport := range s.viewports {
		viewport.Clear()
	}
	if data, ok := selection.Data(); ok {
		s.viewports[s.scope.Data].Reveal(sourceRow(data))
	}
	if path, ok := selection.Schema(); ok {
		loc := values.NewLocation(s.scope.Source, s.scope.Revision, path)
		s.viewports[s.scope.Structure].Reveal(sourceRow(loc))
	}
}

func sourceRow(location values.Location) values.RowIdentity {
	return values.NewRowIdentity(values.RowInput{Locations: []values.Location{location}})
}
