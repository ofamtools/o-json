package main

import "ofam.dev/o-json/subsystems/values"

func operationSteps(ops []Operation) []values.Step {
	out := make([]values.Step, len(ops))
	for i, op := range ops {
		out[i] = operationStep(op)
	}
	return out
}

func operationStep(op Operation) values.Step {
	return values.Step{
		Kind: op.Kind, Paths: operationPaths(op.Paths), Path: operationPath(op.Path),
		Grain: operationPath(op.Grain), Fields: op.Fields, Cross: op.Cross, Inner: op.Inner,
		Desc: op.Desc, PreserveEmpty: op.PreserveEmpty, Field: op.Field, Name: op.Name,
		Mode: op.Mode, Query: op.Query,
	}
}

func legacyOperation(op values.Step) Operation {
	return Operation{
		Kind: op.Kind, Paths: legacyPaths(op.Paths), Path: legacyPath(op.Path),
		Grain: legacyPath(op.Grain), Fields: op.Fields, Cross: op.Cross, Inner: op.Inner,
		Desc: op.Desc, PreserveEmpty: op.PreserveEmpty, Field: op.Field, Name: op.Name,
		Mode: op.Mode, Query: op.Query,
	}
}

func operationPaths(paths []Path) []values.Path {
	if paths == nil {
		return nil
	}
	out := make([]values.Path, len(paths))
	for i, path := range paths {
		out[i] = operationPath(path)
	}
	return out
}

func legacyPaths(paths []values.Path) []Path {
	if paths == nil {
		return nil
	}
	out := make([]Path, len(paths))
	for i, path := range paths {
		out[i] = legacyPath(path)
	}
	return out
}

func operationPath(path Path) values.Path {
	var out values.Path
	for _, part := range path {
		input := values.SegmentInput{Kind: values.SegmentKey, Key: part.Key}
		if part.Array {
			input.Kind = values.SegmentWildcard
		} else if part.Indexed {
			input.Kind, input.Index = values.SegmentIndex, part.Index
		}
		out = out.Child(values.NewSegment(input))
	}
	return out
}

func legacyPath(path values.Path) Path {
	if path.IsRoot() {
		return nil
	}
	out := make(Path, 0, path.Depth())
	for i := range path.Depth() {
		part, _ := path.At(i)
		key, _ := part.Key()
		index, indexed := part.Index()
		out = append(out, PathPart{Key: key, Index: index, Indexed: indexed, Array: part.IsWildcard()})
	}
	return out
}
