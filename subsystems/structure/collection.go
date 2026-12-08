package structure

import "ofam.dev/o-json/subsystems/values"

// CollectionInput binds the wildcard pattern to an ordered document revision.
type CollectionInput struct {
	Root     values.Value
	Revision values.Revision
	Pattern  values.Path
}

type Collection struct {
	scope CollectionInput
}

func NewCollection(input CollectionInput) Collection { return Collection{scope: input} }

func (c Collection) Matches() values.MatchSet {
	var matches []values.Match
	c.walk(func(value values.Value, path values.Path) {
		if path.Depth() == c.scope.Pattern.Depth() {
			location := values.NewLocation(c.scope.Revision.Ref(), c.scope.Revision, path)
			matches = append(matches, values.NewMatch(value, location))
		}
	})
	return values.NewMatchSet(matches)
}

// walk visits every existing prefix in document order, including the root.
func (c Collection) walk(visit func(values.Value, values.Path)) {
	collectWild(c.scope.Root, c.scope.Pattern, values.Path{}, visit)
}

func collectWild(value values.Value, pattern, path values.Path, visit func(values.Value, values.Path)) {
	visit(value, path)
	step, ok := pattern.At(path.Depth())
	if !ok {
		return
	}
	if step.IsWildcard() {
		walkArray(value, pattern, path, visit)
		return
	}
	if child, ok := value.At(step); ok {
		collectWild(child, pattern, path.Child(step), visit)
	}
}

func walkArray(value values.Value, pattern, path values.Path, visit func(values.Value, values.Path)) {
	if value.Kind() != values.ArrayKind {
		return
	}
	children := value.Children()
	for i := 0; i < children.ItemCount(); i++ {
		child, _ := children.At(i)
		collectWild(child.Value(), pattern, path.Child(child.Segment()), visit)
	}
}
