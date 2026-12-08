package main

import (
	"errors"
	"strings"

	"ofam.dev/o-json/subsystems/transforms"
	"ofam.dev/o-json/subsystems/values"
)

// Operation is one step of a pipeline. Kinds: project, flatten,
// array-object, object-array, wrap-object, wrap-array, object-values,
// object-keys, hoist, nest, group, rename, drop, sort, filter, scope,
// coalesce, cast, dedupe, unwind, redact, pivot, unpivot.
type Operation struct {
	Kind          string   `json:"kind"`
	Paths         []Path   `json:"paths,omitempty"`
	Path          Path     `json:"path,omitempty"`
	Grain         Path     `json:"grain,omitempty"`
	Fields        []string `json:"fields,omitempty"`
	Cross         bool     `json:"cross,omitempty"`
	Inner         bool     `json:"inner,omitempty"`
	Desc          bool     `json:"desc,omitempty"`
	PreserveEmpty bool     `json:"preserveEmpty,omitempty"`
	Field         string   `json:"field,omitempty"`
	Name          string   `json:"name,omitempty"`
	Mode          string   `json:"mode,omitempty"`
	Query         string   `json:"query,omitempty"`
}

// FilterModes lists the filter modes in cycle order.
var FilterModes = []string{"substring", "fuzzy", "regex", "eq", "ne", "contains", "gt", "lt"}

func hasWild(p Path) bool {
	for _, s := range p {
		if s.Array {
			return true
		}
	}
	return false
}

func (o Object) index(key string) int {
	for i, f := range o {
		if f.Key == key {
			return i
		}
	}
	return -1
}

// ApplyPipeline runs the shared ordered transform pipeline.
func ApplyPipeline(v any, ops []Operation) (any, error) {
	change, err := EvaluateOperations(v, values.Revision{}, ops)
	if err != nil {
		return nil, err
	}
	return operationLegacyValue(change.Value()), nil
}

// EvaluateOperations returns the candidate and its proven source-to-result mapping.
func EvaluateOperations(v any, revision values.Revision, ops []Operation) (values.Change, error) {
	return transforms.Evaluate(operationInput(v, revision, ops))
}

func operationInput(v any, revision values.Revision, ops []Operation) values.TransformInput {
	return values.TransformInput{
		Root: operationValue(v), Revision: revision,
		Recipe: values.RecipeInput{Steps: operationSteps(ops)},
		JSON:   values.JSONCodec{Encode: encodeOperationJSON, Decode: decodeOperationJSON},
	}
}

func Project(v any, paths []Path) any {
	plan := transforms.Projection(operationPaths(paths))
	return operationLegacyValue(plan.Apply(operationValue(v)))
}

func ResolveOperation(v any, op Operation) (Operation, error) {
	step, err := transforms.Resolve(operationValue(v), operationStep(op))
	return legacyOperation(step), legacyOperationError(err)
}

func ResolveStep(v any, pipeline []Operation, op Operation) (Operation, error) {
	plan := transforms.NewPipeline(operationInput(v, values.Revision{}, pipeline))
	step, err := plan.Resolve(operationStep(op))
	return legacyOperation(step), legacyOperationError(err)
}

func SiblingArrays(v any, paths []Path) []Path {
	return legacyPaths(transforms.SiblingArrays(operationValue(v), operationPaths(paths)))
}

func selectPath(v any, p Path) any {
	return operationLegacyValue(transforms.Select(operationValue(v), operationPath(p)))
}

func columnNames(paths []Path) []string {
	return transforms.ColumnNames(operationPaths(paths))
}

// cell is a row's value for a flat column; missing reads as null.
func cell(row any, col string) any {
	x, _ := Lookup(row, col)
	return x
}

// jqString is jq's tostring: strings as they are, anything else as JSON.
func jqString(v any) string {
	if s, ok := v.(string); ok {
		return s
	}
	b, _ := FormatJSON(v, false)
	return string(b)
}

// GrainError reports selected fields under unrelated arrays tied at the
// deepest nesting depth. Pick one of the Candidates as the grain or cross join.
type GrainError struct{ Candidates []Path }

func (e *GrainError) Error() string {
	names := make([]string, len(e.Candidates))
	for i, c := range e.Candidates {
		names[i] = c.String()
	}
	return "fields span unrelated arrays (" + strings.Join(names, ", ") + "): choose a row grain or a cross join"
}

func legacyOperationError(err error) error {
	var grain *transforms.GrainError
	if errors.As(err, &grain) {
		return &GrainError{Candidates: legacyPaths(grain.Candidates())}
	}
	return err
}
