package values

// PairScope anchors the two regions in one verified coordinate space.
type PairScope struct {
	Structure Ref
	Data      Ref
	Source    Ref
	Revision  Revision
}

type SelectionEvent struct {
	Region   Ref
	Location Location
	Identity RowIdentity
}

type MatchKind uint8

const (
	MatchAbsent MatchKind = iota
	MatchExact
	MatchAncestor
	MatchDescendant
)

// PairData carries presence independently of the path value.
type PairData struct {
	Schema    Path
	HasSchema bool
	Data      Location
	HasData   bool
	Match     MatchKind
}

type PairSelection struct {
	data PairData
}

func NewPairSelection(input PairData) PairSelection {
	return PairSelection{data: input}
}

func (s PairSelection) Schema() (Path, bool)   { return s.data.Schema, s.data.HasSchema }
func (s PairSelection) Data() (Location, bool) { return s.data.Data, s.data.HasData }
func (s PairSelection) Match() MatchKind       { return s.data.Match }
