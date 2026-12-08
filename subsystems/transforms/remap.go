package transforms

import (
	"ofam.dev/o-json/subsystems/values"
)

type pathTracker struct {
	mappings []values.PathMapping
}

func trackPaths(root Value, track bool) *pathTracker {
	tracker := &pathTracker{}
	if track {
		tracker.seed(root)
	}
	return tracker
}

func (t *pathTracker) seed(root Value) {
	t.mappings = allPaths(nil, root, Path{})
}

func allPaths(out []values.PathMapping, value Value, path Path) []values.PathMapping {
	out = append(out, values.PathMapping{From: path, To: path})
	children := value.Children()
	for i := range children.ItemCount() {
		child, _ := children.At(i)
		out = allPaths(out, child.Value(), path.Child(child.Segment()))
	}
	return out
}

func (t *pathTracker) Map() values.PathMap {
	return values.NewPathMap(t.mappings)
}

func (t *pathTracker) Advance(e evaluator, before, after Value, scope Path, op Step) {
	if len(t.mappings) == 0 || op.Kind == "scope" && op.Mode != "select" {
		return
	}
	next := t.mappings[:0]
	if op.Kind == "scope" {
		t.mappings = keepSelected(next, t.mappings, before, op.Path)
		return
	}
	plans := make(map[string]pathPlan)
	for _, mapping := range t.mappings {
		to, ok := e.remapScoped(plans, before, scope, op, mapping.To)
		if ok {
			if _, found := to.Lookup(after); found {
				next = append(next, values.PathMapping{From: mapping.From, To: to})
			}
		}
	}
	t.mappings = next
}

func keepSelected(out, mappings []values.PathMapping, before Value, selector Path) []values.PathMapping {
	destinations := make(map[string]Path)
	selectionRoots(destinations, before, selector, Path{}, 0)
	for _, mapping := range mappings {
		from := mapping.To.Prefix(selector.Depth())
		if to, ok := destinations[from.String()]; ok && mapping.To.Depth() >= selector.Depth() {
			out = append(out, values.PathMapping{From: mapping.From, To: concatPath(to, slicePath(mapping.To, selector.Depth()))})
		}
	}
	return out
}

func selectionRoots(out map[string]Path, root Value, selector, path Path, depth int) {
	part, ok := selector.At(depth)
	if !ok {
		to := Path{}
		if !selector.IsConcrete() {
			to = to.Child(indexSegment(len(out)))
		}
		out[path.String()] = to
		return
	}
	if part.IsWildcard() {
		items, _ := array(root)
		for i, child := range items {
			selectionRoots(out, child, selector, path.Child(indexSegment(i)), depth+1)
		}
		return
	}
	// Selection emits null placeholders for missing paths, which also take
	// positions in the result. No existing source coordinate maps to them.
	child, _ := root.At(part)
	selectionRoots(out, child, selector, path.Child(part), depth+1)
}

type pathPlan func(Path) (Path, bool)

func (e evaluator) remapScoped(plans map[string]pathPlan, before Value, scope Path, op Step, old Path) (Path, bool) {
	if old.Depth() < scope.Depth() || !updateScopeMatches(scope, old) {
		return old, true
	}
	base := old.Prefix(scope.Depth())
	key := base.String()
	plan, found := plans[key]
	if !found {
		source, _ := base.Lookup(before)
		plan = e.remapPlan(source, op)
		plans[key] = plan
	}
	rel, survives := plan(slicePath(old, scope.Depth()))
	return concatPath(base, rel), survives
}

func updateScopeMatches(scope, old Path) bool {
	for i := range scope.Depth() {
		step, _ := scope.At(i)
		candidate, _ := old.At(i)
		if !step.IsWildcard() && !step.Matches(candidate) {
			return false
		}
	}
	return true
}

func (e evaluator) remapPlan(root Value, op Step) pathPlan {
	switch op.Kind {
	case "rename", "drop":
		return func(p Path) (Path, bool) { return remapRowField(root, p, op) }
	case "sort", "filter", "dedupe":
		return e.remapOrder(root, op)
	case "wrap-object":
		return prependPath(keySegment(op.Name))
	case "wrap-array":
		return prependPath(indexSegment(0))
	case "cast", "coalesce", "redact":
		return unchangedPath
	case "project":
		return Projection(op.Paths).mapPath(root)
	default:
		return e.reshapePathPlan(root, op)
	}
}

func (e evaluator) reshapePathPlan(root Value, op Step) pathPlan {
	switch op.Kind {
	case "array-object":
		return e.arrayObjectPaths(root, op)
	case "object-array", "object-values":
		return objectArrayPaths(root)
	default:
		return func(Path) (Path, bool) { return Path{}, false }
	}
}

func prependPath(part Segment) pathPlan {
	prefix := (Path{}).Child(part)
	return func(p Path) (Path, bool) { return concatPath(prefix, p), true }
}

func unchangedPath(p Path) (Path, bool) { return p, true }

func remapRowField(root Value, p Path, op Step) (Path, bool) {
	depth := 0
	if root.Kind() == values.ArrayKind {
		depth = 1
	}
	part, ok := p.At(depth)
	if !ok {
		return p, true
	}
	key, isKey := part.Key()
	if !isKey || key != op.Field {
		return p, true
	}
	if op.Kind == "drop" {
		return Path{}, false
	}
	to := p.Prefix(depth).Child(keySegment(op.Name))
	return concatPath(to, slicePath(p, depth+1)), true
}

func (e evaluator) remapOrder(root Value, op Step) pathPlan {
	items, _ := array(root)
	var order []int
	switch op.Kind {
	case "sort":
		order = sortOrder(items, op.Field, op.Desc)
	case "dedupe":
		order = e.dedupeOrder(items, op.Field)
	case "filter":
		keep := e.predicate(op)
		for i, item := range items {
			if keep(item) {
				order = append(order, i)
			}
		}
	}
	dest := make(map[int]Segment, len(order))
	for i, old := range order {
		dest[old] = indexSegment(i)
	}
	return remapFirst(dest, func(s Segment) (int, bool) { return s.Index() })
}

func (e evaluator) arrayObjectPaths(root Value, op Step) pathPlan {
	items, _ := array(root)
	dest := make(map[int]Segment, len(items))
	key := mustPath(op.Field)
	for i, item := range items {
		dest[i] = keySegment(e.stringify(Select(item, key)))
	}
	return remapFirst(dest, func(s Segment) (int, bool) { return s.Index() })
}

func objectArrayPaths(root Value) pathPlan {
	fields, _ := object(root)
	dest := make(map[string]Segment, len(fields))
	for i, field := range fields {
		dest[field.Key] = indexSegment(i)
	}
	return remapFirst(dest, func(s Segment) (string, bool) { return s.Key() })
}

func remapFirst[K comparable](dest map[K]Segment, key func(Segment) (K, bool)) pathPlan {
	return func(p Path) (Path, bool) {
		part, exists := p.At(0)
		if !exists {
			return p, true
		}
		old, _ := key(part)
		next, survives := dest[old]
		return concatPath((Path{}).Child(next), slicePath(p, 1)), survives
	}
}

func (s *Selection) mapPath(root Value) pathPlan {
	return func(path Path) (Path, bool) { return s.remapProjection(root, path, Path{}, 0) }
}

func (s *Selection) remapProjection(root Value, old, prefix Path, depth int) (Path, bool) {
	part, exists := old.At(depth)
	if s.terminal || !exists {
		return concatPath(prefix, slicePath(old, depth)), true
	}
	child, mapped := s.projectedChild(root, part)
	if child == nil {
		return Path{}, false
	}
	value, _ := root.At(part)
	return child.remapProjection(value, old, prefix.Child(mapped), depth+1)
}

func (s *Selection) projectedChild(root Value, part Segment) (*Selection, Segment) {
	if root.Kind() == values.ArrayKind {
		for _, child := range s.children {
			if child.Segment().IsWildcard() {
				return child, part
			}
		}
	}
	index := 0
	for _, child := range s.children {
		step := child.Segment()
		if step.Kind() == part.Kind() && step.Matches(part) {
			if step.Kind() == values.SegmentIndex {
				return child, indexSegment(index)
			}
			return child, step
		}
		if _, found := root.At(step); found && step.Kind() == values.SegmentIndex {
			index++
		}
	}
	return nil, Segment{}
}
