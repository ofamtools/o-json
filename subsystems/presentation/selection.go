package presentation

import "ofam.dev/o-json/subsystems/values"

// SelectionInput describes the identities in displayed order and a verified
// target location. Descendants permits reveal inside a projected container.
type SelectionInput struct {
	Rows        []values.RowIdentity
	Target      values.Location
	Present     bool
	Descendants bool
}

// Selection maps a semantic location to a visible display row.
type Selection struct{ input SelectionInput }

func NewSelection(input SelectionInput) Selection { return Selection{input: input} }

func (s Selection) Resolve() (int, bool) {
	row, match := s.Match()
	return row, match != values.MatchAbsent
}

// Match returns the display row and the relationship to the target. Rows
// without a source location do not participate.
func (s Selection) Match() (int, values.MatchKind) {
	if !s.input.Present {
		return -1, values.MatchAbsent
	}
	row, kind, depth := -1, values.MatchAbsent, -1
	for i, identity := range s.input.Rows {
		locations := identity.Locations()
		for j := range locations.ItemCount() {
			location, _ := locations.At(j)
			match, specificity := s.classify(location)
			if match == values.MatchExact {
				return i, match
			}
			if betterMatch(match, specificity, kind, depth) {
				row, kind, depth = i, match, specificity
			}
		}
	}
	return row, kind
}

func (s Selection) classify(location values.Location) (values.MatchKind, int) {
	target := s.input.Target
	if location.Equal(target) {
		return values.MatchExact, target.Path().Depth()
	}
	if location.Ref() != target.Ref() || !location.Revision().Equal(target.Revision()) {
		return values.MatchAbsent, 0
	}
	p, q := location.Path(), target.Path()
	if p.Depth() < q.Depth() && p.Equal(q.Prefix(p.Depth())) {
		return values.MatchAncestor, p.Depth()
	}
	if s.input.Descendants && p.Depth() > q.Depth() && q.Equal(p.Prefix(q.Depth())) {
		return values.MatchDescendant, q.Depth()
	}
	return values.MatchAbsent, 0
}

func betterMatch(candidate values.MatchKind, candidateDepth int, current values.MatchKind, currentDepth int) bool {
	switch {
	case candidate == values.MatchAbsent:
		return false
	case current == values.MatchAbsent:
		return true
	case candidate == current:
		return candidateDepth > currentDepth
	}
	return candidate == values.MatchAncestor
}
