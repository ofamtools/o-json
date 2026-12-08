package structure

import "ofam.dev/o-json/subsystems/values"

type Order string

const (
	OrderDocument  Order = "document"
	OrderFrequency Order = "frequency"
)

// StructureInput binds ordered data and optional raw text to one revision.
type StructureInput struct {
	Root     values.Value
	Revision values.Revision
	Order    Order
	Raw      string
}

type ShapeIndex struct {
	input StructureInput
	rows  ShapeRows
	nodes map[string]ShapeRow
	ranks map[string]int
	folds FoldSpans
}

func NewShapeIndex(input StructureInput) ShapeIndex { return ShapeIndex{input: input} }

func (s ShapeIndex) Build() ShapeIndex {
	root := newShapeNode(values.Path{}, "$")
	root.observe(s.input.Root)
	s.ranks = make(map[string]int)
	root.rank(s.ranks)
	s.rows = ShapeRows{}
	s.nodes = make(map[string]ShapeRow, len(s.ranks))
	row := root.seal(1, s.input.Order)
	s.addRow(row)
	s.folds = scanSpans(s.input.Raw, s.input.Revision.Ref())
	return s
}

func (s *ShapeIndex) addRow(row ShapeRow) {
	s.rows = s.rows.append(row)
	s.nodes[row.Path().String()] = row
	children := row.Children()
	for i := 0; i < children.ItemCount(); i++ {
		child, _ := children.At(i)
		s.addRow(child)
	}
}

func (s ShapeIndex) Rows() ShapeRows           { return s.rows }
func (s ShapeIndex) Revision() values.Revision { return s.input.Revision }
func (s ShapeIndex) FoldSpans() FoldSpans      { return s.folds }

func (s ShapeIndex) Find(path values.Path) (ShapeRow, bool) {
	return s.findPattern(path.Wild())
}

func (s ShapeIndex) findPattern(pattern values.Path) (ShapeRow, bool) {
	row, ok := s.nodes[pattern.String()]
	return row, ok
}

// SchemaPath normalizes concrete array indexes and finds the nearest real
// schema node at or above the result.
func (s ShapeIndex) SchemaPath(concrete values.Path) (values.Path, values.MatchKind) {
	pattern := concrete.Wild()
	for depth := pattern.Depth(); depth >= 0; depth-- {
		if row, ok := s.findPattern(pattern.Prefix(depth)); ok {
			if depth == pattern.Depth() {
				return row.Path(), values.MatchExact
			}
			return row.Path(), values.MatchAncestor
		}
	}
	return values.Path{}, values.MatchAbsent
}

// Resolve prioritizes a complete match and uses continuity only in this
// revision. The longest available ancestor is returned when no match exists.
func (s ShapeIndex) Resolve(pattern values.Path, preferred values.Location) (values.Location, values.MatchKind) {
	if s.nodes == nil {
		return values.Location{}, values.MatchAbsent
	}
	anchor := s.continuity(preferred)
	if pattern.Matches(anchor) {
		if _, exists := anchor.Lookup(s.input.Root); exists {
			return s.location(anchor), values.MatchExact
		}
	}
	collection := NewCollection(CollectionInput{Root: s.input.Root, Revision: s.input.Revision, Pattern: pattern})
	if matches := collection.Matches(); !matches.Empty() {
		match := closestMatch(matches, anchor)
		return match.Location(), values.MatchExact
	}
	ancestor := nearestExistingAncestor(collection, anchor)
	return s.location(ancestor), values.MatchAncestor
}

func (s ShapeIndex) continuity(preferred values.Location) values.Path {
	if preferred.Ref() == s.input.Revision.Ref() && preferred.Revision().Equal(s.input.Revision) && preferred.Path().IsConcrete() {
		return preferred.Path()
	}
	return values.Path{}
}

func (s ShapeIndex) location(path values.Path) values.Location {
	return values.NewLocation(s.input.Revision.Ref(), s.input.Revision, path)
}

func closestMatch(matches values.MatchSet, anchor values.Path) values.Match {
	var best values.Match
	bestPrefix := -1
	for i := 0; i < matches.ItemCount(); i++ {
		match, _ := matches.At(i)
		if prefix := commonDepth(match.Path(), anchor); prefix > bestPrefix {
			best, bestPrefix = match, prefix
			if bestPrefix == anchor.Depth() {
				break
			}
		}
	}
	return best
}

func nearestExistingAncestor(collection Collection, anchor values.Path) values.Path {
	var best values.Path
	bestPrefix := 0
	collection.walk(func(_ values.Value, path values.Path) {
		prefix := commonDepth(path, anchor)
		if path.Depth() > best.Depth() || (path.Depth() == best.Depth() && prefix > bestPrefix) {
			best, bestPrefix = path, prefix
		}
	})
	return best
}

func commonDepth(a, b values.Path) int {
	depth := 0
	for depth < min(a.Depth(), b.Depth()) {
		left, _ := a.At(depth)
		right, _ := b.At(depth)
		if left != right {
			break
		}
		depth++
	}
	return depth
}
