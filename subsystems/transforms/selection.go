package transforms

import "ofam.dev/o-json/subsystems/values"

// Selection represents one part of a planned projection. A terminal keeps
// its value and, in a relation, names its output column.
type Selection struct {
	part     Segment
	terminal bool
	column   string
	children []*Selection
}

func Projection(paths []Path) *Selection { return buildSelection(paths, nil) }

func buildSelection(paths []Path, columns []string) *Selection {
	root := &Selection{}
	for i, path := range paths {
		node := root
		for depth := range path.Depth() {
			part, _ := path.At(depth)
			node = node.child(part)
		}
		if columns == nil {
			node.mark("")
		} else if columns[i] != "" {
			node.mark(columns[i])
		}
	}
	return root
}

func (s *Selection) child(part Segment) *Selection {
	for _, candidate := range s.children {
		if candidate.Segment().Matches(part) && part.Matches(candidate.Segment()) {
			return candidate
		}
	}
	child := &Selection{part: part}
	s.children = append(s.children, child)
	return child
}

func (s *Selection) mark(column string)     { s.terminal, s.column = true, column }
func (s *Selection) Segment() Segment       { return s.part }
func (s *Selection) Terminal() bool         { return s.terminal }
func (s *Selection) Column() string         { return s.column }
func (s *Selection) ChildCount() int        { return len(s.children) }
func (s *Selection) Child(i int) *Selection { return s.children[i] }

func (s *Selection) HasArray() bool {
	if s.part.IsWildcard() {
		return true
	}
	for _, child := range s.children {
		if child.HasArray() {
			return true
		}
	}
	return false
}

// Terms visits terminal selections in column order.
func (s *Selection) Terms(relative Path, visit func(*Selection, Path)) {
	if s.terminal {
		visit(s, relative)
	}
	for _, child := range s.children {
		child.Terms(relative.Child(child.Segment()), visit)
	}
}

func (s *Selection) NullRow() Value {
	row := Object{}
	s.Terms(Path{}, func(term *Selection, _ Path) {
		row = append(row, Field{Key: term.Column()})
	})
	return row.value()
}

func (s *Selection) Apply(v Value) Value {
	if s.terminal {
		return v
	}
	switch v.Kind() {
	case values.ObjectKind:
		return s.projectObject(v)
	case values.ArrayKind:
		return s.projectArray(v)
	default:
		return Value{}
	}
}

func (s *Selection) projectObject(v Value) Value {
	var out Object
	for _, child := range s.children {
		part := child.Segment()
		if key, ok := part.Key(); ok {
			next, _ := v.At(part)
			out = append(out, Field{Key: key, Value: child.Apply(next)})
		}
	}
	if len(out) == 0 {
		return Value{}
	}
	return out.value()
}

func (s *Selection) projectArray(v Value) Value {
	for _, child := range s.children {
		if child.Segment().IsWildcard() {
			items, _ := array(v)
			for i, item := range items {
				items[i] = child.Apply(item)
			}
			return arrayValue(items)
		}
	}
	var out []Value
	indexed := false
	for _, child := range s.children {
		part := child.Segment()
		if _, ok := part.Index(); ok {
			indexed = true
			if item, found := v.At(part); found {
				out = append(out, child.Apply(item))
			}
		}
	}
	if indexed {
		return arrayValue(out)
	}
	return Value{}
}
