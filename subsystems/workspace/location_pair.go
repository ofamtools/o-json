package workspace

import (
	"ofam.dev/o-json/subsystems/structure"
	"ofam.dev/o-json/subsystems/values"
)

// LocationPair associates schema and concrete paths in a verified source
// coordinate space. Its selection is independent of the visible row.
type LocationPair struct {
	scope     values.PairScope
	index     structure.ShapeIndex
	selection values.PairSelection
}

func NewLocationPair(scope values.PairScope, index structure.ShapeIndex) *LocationPair {
	return &LocationPair{scope: scope, index: index}
}

func (p *LocationPair) Selection() values.PairSelection { return p.selection }

func (p *LocationPair) Paired() bool {
	return p.scope.Source != (values.Ref{}) &&
		p.scope.Structure != (values.Ref{}) &&
		p.scope.Data != (values.Ref{}) &&
		p.scope.Structure != p.scope.Data &&
		p.scope.Revision.Ref() == p.scope.Source &&
		p.index.Revision().Equal(p.scope.Revision)
}

func (p *LocationPair) Clear() {
	p.scope, p.index, p.selection = values.PairScope{}, structure.ShapeIndex{}, values.PairSelection{}
}

func (p *LocationPair) FromStructure(event values.SelectionEvent) values.PairSelection {
	if !p.Paired() || event.Region != p.scope.Structure {
		return p.selection
	}
	if event.Location.Ref() == (values.Ref{}) {
		p.selection = values.PairSelection{}
		return p.selection
	}
	if !p.inScope(event.Location) {
		return p.selection
	}
	prior, _ := p.selection.Data()
	return p.resolve(event.Location.Path().Wild(), prior)
}

func (p *LocationPair) FromData(event values.SelectionEvent) values.PairSelection {
	if !p.Paired() || event.Region != p.scope.Data {
		return p.selection
	}
	location, ok := exactLocation(event)
	if !ok || !p.inScope(location) || !location.Path().IsConcrete() {
		p.selection = values.PairSelection{}
		return p.selection
	}
	return p.fromConcrete(location)
}

func (p *LocationPair) Rebase(change SourceChange) values.PairSelection {
	p.index, p.scope.Revision = change.Index, change.Index.Revision()
	if !p.Paired() {
		p.Clear()
		return p.selection
	}
	pattern, hasPattern := p.selection.Schema()
	prior, hasData := p.selection.Data()
	if hasData {
		path, survives := remapPath(prior.Path(), change.Remap)
		prior = values.NewLocation(p.scope.Source, p.scope.Revision, path)
		if survives {
			if current := p.fromConcrete(prior); current.Match() != values.MatchAbsent {
				return current
			}
		}
	}
	if hasPattern {
		return p.resolve(pattern, prior)
	}
	p.selection = values.PairSelection{}
	return p.selection
}

func (p *LocationPair) inScope(loc values.Location) bool {
	return loc.Ref() == p.scope.Source && loc.Revision().Equal(p.scope.Revision)
}

func (p *LocationPair) resolve(pattern values.Path, preferred values.Location) values.PairSelection {
	anchor, match := p.index.Resolve(pattern, preferred)
	p.selection = values.NewPairSelection(values.PairData{
		Schema: pattern, HasSchema: true, Data: anchor, HasData: match != values.MatchAbsent, Match: match,
	})
	return p.selection
}

func (p *LocationPair) fromConcrete(location values.Location) values.PairSelection {
	path := location.Path()
	anchor, concreteMatch := p.index.Resolve(path, location)
	if concreteMatch != values.MatchExact || !anchor.Path().Equal(path) {
		p.selection = values.PairSelection{}
		return p.selection
	}
	pattern, match := p.index.SchemaPath(path.Wild())
	p.selection = values.NewPairSelection(values.PairData{
		Schema: pattern, HasSchema: match != values.MatchAbsent, Data: location, HasData: true, Match: match,
	})
	return p.selection
}

// A multi-source row contributes only when the event explicitly selects one
// of its locations. The row itself has no unique source location.
func exactLocation(event values.SelectionEvent) (values.Location, bool) {
	locations := event.Identity.Locations()
	if locations.Empty() {
		return values.Location{}, false
	}
	if locations.ItemCount() == 1 && event.Location.Ref() == (values.Ref{}) {
		return locations.At(0)
	}
	for i := range locations.ItemCount() {
		loc, _ := locations.At(i)
		if loc.Equal(event.Location) {
			return loc, true
		}
	}
	return values.Location{}, false
}

func remapPath(path values.Path, changes []PathRemap) (values.Path, bool) {
	var best *PathRemap
	for i := range changes {
		change := &changes[i]
		depth := change.From.Depth()
		if depth <= path.Depth() && change.From.Matches(path.Prefix(depth)) &&
			(best == nil || depth > best.From.Depth()) {
			best = change
		}
	}
	if best == nil {
		return path, true
	}
	if best.Removed {
		return path, false
	}
	result := best.To
	for i := best.From.Depth(); i < path.Depth(); i++ {
		segment, _ := path.At(i)
		result = result.Child(segment)
	}
	return result, true
}

func (p *LocationPair) revision() values.Revision { return p.scope.Revision }
