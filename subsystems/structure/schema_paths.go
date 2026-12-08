package structure

import (
	"slices"
	"sort"

	"ofam.dev/o-json/subsystems/values"
)

// ExpandPaths projects requested paths to schema leaves. Explicit array
// indexes stay in the output, and a requested path missing from the schema
// stays addressable.
func (s ShapeIndex) ExpandPaths(paths []values.Path) []values.Path {
	if len(paths) == 0 {
		paths = []values.Path{{}}
	}
	var out []values.Path
	seen := make(map[string]bool)
	add := func(path values.Path) {
		if key := path.String(); !seen[key] {
			seen[key] = true
			out = append(out, path)
		}
	}
	for _, path := range paths {
		if row, ok := s.Find(path); ok {
			expandLeaves(row, path, add)
		} else {
			add(path)
		}
	}
	return out
}

func expandLeaves(row ShapeRow, path values.Path, add func(values.Path)) {
	children := row.Children()
	if children.Empty() {
		add(path)
		return
	}
	for i := 0; i < children.ItemCount(); i++ {
		child, _ := children.At(i)
		segment, _ := child.Path().At(path.Depth())
		expandLeaves(child, path.Child(segment), add)
	}
}

// DocumentOrder ranks paths by first schema appearance even when Rows uses an
// alternate order. Paths outside the index retain their relative order.
func (s ShapeIndex) DocumentOrder(paths []values.Path) []values.Path {
	ranks := make(map[string]int, len(paths))
	for _, path := range paths {
		key := path.String()
		if rank, ok := s.ranks[path.Wild().String()]; ok {
			ranks[key] = rank
		}
	}
	out := slices.Clone(paths)
	sort.SliceStable(out, func(i, j int) bool {
		left, leftOK := ranks[out[i].String()]
		right, rightOK := ranks[out[j].String()]
		return leftOK && (!rightOK || left < right)
	})
	return out
}

// RootRelative accepts shorthand keys below root arrays. When a mixed node
// has a key and an array branch, the explicit key wins as in baseline flatten.
func (s ShapeIndex) RootRelative(paths []values.Path) []values.Path {
	out := make([]values.Path, len(paths))
	for i, path := range paths {
		out[i] = s.rootRelative(path)
	}
	return out
}

func (s ShapeIndex) rootRelative(path values.Path) values.Path {
	first, ok := path.At(0)
	if !ok || first.Kind() != values.SegmentKey {
		return path
	}
	wild := values.NewSegment(values.SegmentInput{Kind: values.SegmentWildcard})
	var prefix values.Path
	for {
		if _, keyExists := s.findPattern(prefix.Child(first)); keyExists {
			break
		}
		element := prefix.Child(wild)
		if _, exists := s.findPattern(element); !exists {
			break
		}
		prefix = element
	}
	for i := 0; i < path.Depth(); i++ {
		part, _ := path.At(i)
		prefix = prefix.Child(part)
	}
	return prefix
}
