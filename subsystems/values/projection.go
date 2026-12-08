package values

import "slices"

// RowInput identifies a projected row or cell with its ordered source
// contributors. A display-only row supplies a discriminator alone.
type RowInput struct {
	Locations     []Location
	Discriminator string
}

type RowIdentity struct {
	locations     Locations
	discriminator string
}

func NewRowIdentity(input RowInput) RowIdentity {
	return RowIdentity{
		locations:     Locations{items: slices.Clone(input.Locations)},
		discriminator: input.Discriminator,
	}
}

func (r RowIdentity) Locations() Locations  { return r.locations }
func (r RowIdentity) HasSource() bool       { return !r.locations.Empty() }
func (r RowIdentity) Discriminator() string { return r.discriminator }

type Locations struct {
	items []Location
}

func (l Locations) ItemCount() int { return len(l.items) }
func (l Locations) Empty() bool    { return len(l.items) == 0 }
func (l Locations) At(index int) (Location, bool) {
	return itemAt(l.items, index)
}

// Match binds a subtree and its original concrete source coordinate.
type Match struct {
	value    Value
	location Location
}

func NewMatch(value Value, location Location) Match {
	return Match{value: value, location: location}
}

func (m Match) Value() Value       { return m.value }
func (m Match) Path() Path         { return m.location.Path() }
func (m Match) Location() Location { return m.location }

type MatchSet struct {
	matches []Match
}

func NewMatchSet(matches []Match) MatchSet {
	return MatchSet{matches: slices.Clone(matches)}
}

func (s MatchSet) ItemCount() int { return len(s.matches) }
func (s MatchSet) Empty() bool    { return len(s.matches) == 0 }
func (s MatchSet) At(index int) (Match, bool) {
	return itemAt(s.matches, index)
}
