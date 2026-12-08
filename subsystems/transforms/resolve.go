package transforms

import (
	"errors"

	"ofam.dev/o-json/subsystems/structure"
	"ofam.dev/o-json/subsystems/values"
)

func shape(root Value) structure.ShapeIndex {
	return structure.Index(structure.StructureInput{Root: root})
}

// SiblingArrays returns unrelated branches tied at the deepest row grain.
func SiblingArrays(root Value, paths []Path) []Path {
	index := shape(root)
	_, ties := autoGrain(index.ExpandPaths(index.RootRelative(paths)))
	return ties
}

// Resolve makes a step explicit against the shape of its input.
func Resolve(root Value, op Step) (Step, error) {
	switch op.Kind {
	case "flatten":
		index := shape(root)
		op.Paths = index.ExpandPaths(index.RootRelative(op.Paths))
		if !op.Grain.IsRoot() {
			op.Grain = index.RootRelative([]Path{op.Grain})[0]
		}
		if !op.Cross && op.Grain.IsRoot() {
			if _, ties := autoGrain(op.Paths); ties != nil {
				return op, &GrainError{candidates: ties}
			}
		}
	case "project":
		op.Paths = shape(root).DocumentOrder(op.Paths)
	}
	return Normalize(op)
}

// Resolve applies the existing recipe and resolves the next operation
// against the values selected by its final active scope.
func (p Pipeline) Resolve(op Step) (Step, error) {
	root, scope, err := p.apply()
	if err != nil {
		return op, err
	}
	if scope.IsRoot() {
		return Resolve(root, op)
	}
	target := Select(root, scope)
	if scope.IsConcrete() {
		target = arrayValue([]Value{target})
	}
	return resolveScoped(target, op)
}

func resolveScoped(target Value, op Step) (Step, error) {
	each := (Path{}).Child(wildcardSegment())
	wide := op
	wide.Paths = []Path{each}
	if len(op.Paths) > 0 {
		wide.Paths = make([]Path, len(op.Paths))
		for i, path := range op.Paths {
			wide.Paths[i] = concatPath(each, path)
		}
	}
	if !op.Grain.IsRoot() {
		wide.Grain = concatPath(each, op.Grain)
	}
	// RootRelative normally stops at an explicit wildcard. Resolve each
	// relative field against the shape of pooled scoped records first.
	if op.Kind == "flatten" {
		wide = widenRelativeFields(target, op, wide, each)
	}
	resolved, err := Resolve(target, wide)
	return narrowScope(resolved, len(op.Paths) > 0 || op.Kind == "flatten", err)
}

func widenRelativeFields(target Value, op, wide Step, each Path) Step {
	index := shape(target)
	for i, path := range op.Paths {
		wide.Paths[i] = relativeInside(index, each, path)
	}
	if !op.Grain.IsRoot() {
		wide.Grain = relativeInside(index, each, op.Grain)
	}
	return wide
}

func relativeInside(index structure.ShapeIndex, prefix, path Path) Path {
	first, ok := path.At(0)
	if !ok || first.Kind() != values.SegmentKey {
		return concatPath(prefix, path)
	}
	for {
		if _, exists := index.Find(prefix.Child(first)); exists {
			break
		}
		next := prefix.Child(wildcardSegment())
		if _, exists := index.Find(next); !exists {
			break
		}
		prefix = next
	}
	return concatPath(prefix, path)
}

func narrowScope(op Step, keepPaths bool, err error) (Step, error) {
	if keepPaths {
		for i := range op.Paths {
			op.Paths[i] = slicePath(op.Paths[i], 1)
		}
	} else {
		op.Paths = nil
	}
	if !op.Grain.IsRoot() {
		op.Grain = slicePath(op.Grain, 1)
	}
	var grain *GrainError
	if errors.As(err, &grain) {
		candidates := grain.Candidates()
		for i := range candidates {
			candidates[i] = slicePath(candidates[i], 1)
		}
		err = &GrainError{candidates: candidates}
	}
	return op, err
}
