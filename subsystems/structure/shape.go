package structure

import (
	"sort"

	"ofam.dev/o-json/subsystems/values"
)

// ShapeRow is the merged shape at one wildcard path. Count is the number of
// observations. Total is the parent observation count for key paths and the
// number of parent arrays for element paths.
type ShapeRow struct {
	path       values.Path
	name       string
	kindCounts map[values.ValueKind]int
	count      int
	total      int
	sample     values.Value
	hasSample  bool
	children   ShapeRows
}

func (r ShapeRow) Path() values.Path                { return r.path }
func (r ShapeRow) Name() string                     { return r.name }
func (r ShapeRow) Count() int                       { return r.count }
func (r ShapeRow) Total() int                       { return r.total }
func (r ShapeRow) Children() ShapeRows              { return r.children }
func (r ShapeRow) Sample() (values.Value, bool)     { return r.sample, r.hasSample }
func (r ShapeRow) KindCount(k values.ValueKind) int { return r.kindCounts[k] }

func (r ShapeRow) Type() string {
	switch len(r.kindCounts) {
	case 0:
		return "empty"
	case 1:
		for kind := range r.kindCounts {
			return kind.String()
		}
	}
	return "mixed"
}

type ShapeRows struct {
	items []ShapeRow
}

func (r ShapeRows) ItemCount() int { return len(r.items) }
func (r ShapeRows) Empty() bool    { return len(r.items) == 0 }

func (r ShapeRows) At(index int) (ShapeRow, bool) {
	if index < 0 || index >= len(r.items) {
		return ShapeRow{}, false
	}
	return r.items[index], true
}

func (r ShapeRows) append(row ShapeRow) ShapeRows {
	r.items = append(r.items, row)
	return r
}

type shapeNode struct {
	path       values.Path
	name       string
	kindCounts map[values.ValueKind]int
	count      int
	sample     values.Value
	hasSample  bool
	children   []*shapeNode
	byStep     map[values.Segment]*shapeNode
}

func newShapeNode(path values.Path, name string) *shapeNode {
	return &shapeNode{path: path, name: name, kindCounts: make(map[values.ValueKind]int)}
}

func (n *shapeNode) observe(value values.Value) {
	n.count++
	n.kindCounts[value.Kind()]++
	switch value.Kind() {
	case values.ArrayKind:
		element := n.child(values.NewSegment(values.SegmentInput{Kind: values.SegmentWildcard}), "[]")
		element.observeElements(value.Children())
	case values.ObjectKind:
		n.observeFields(value.Children())
	default:
		// Follow baseline sampling: first non-null scalar, or null if it is
		// the only scalar kind observed.
		if !n.hasSample || n.sample.Kind() == values.NullKind {
			n.sample, n.hasSample = value, true
		}
	}
}

func (n *shapeNode) child(segment values.Segment, name string) *shapeNode {
	child, ok := n.byStep[segment]
	if !ok {
		child = newShapeNode(n.path.Child(segment), name)
		if n.byStep == nil {
			n.byStep = make(map[values.Segment]*shapeNode)
		}
		n.byStep[segment] = child
		n.children = append(n.children, child)
	}
	return child
}

func (n *shapeNode) observeElements(children values.Children) {
	for i := 0; i < children.ItemCount(); i++ {
		child, _ := children.At(i)
		n.observe(child.Value())
	}
}

func (n *shapeNode) observeFields(children values.Children) {
	for i := 0; i < children.ItemCount(); i++ {
		child, _ := children.At(i)
		key, _ := child.Segment().Key()
		n.child(child.Segment(), key).observe(child.Value())
	}
}

func (n *shapeNode) rank(ranks map[string]int) {
	ranks[n.path.String()] = len(ranks)
	for _, child := range n.children {
		child.rank(ranks)
	}
}

func (n *shapeNode) seal(total int, order Order) ShapeRow {
	children := ShapeRows{}
	for _, child := range n.children {
		childTotal := n.count
		if segment, _ := child.path.At(n.path.Depth()); segment.IsWildcard() {
			childTotal = n.kindCounts[values.ArrayKind]
		}
		children = children.append(child.seal(childTotal, order))
	}
	if order == OrderFrequency {
		children = children.byFrequency()
	}
	return ShapeRow{path: n.path, name: n.name, kindCounts: n.kindCounts, count: n.count,
		total: total, sample: n.sample, hasSample: n.hasSample, children: children}
}

func (r ShapeRows) byFrequency() ShapeRows {
	sort.SliceStable(r.items, func(i, j int) bool { return r.items[i].Count() > r.items[j].Count() })
	return r
}
