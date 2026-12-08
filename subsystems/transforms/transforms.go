// Package transforms evaluates operations and projects relations from ordered documents.
package transforms

import "ofam.dev/o-json/subsystems/values"

type Transforms struct{}

func New() Transforms { return Transforms{} }

func (Transforms) Evaluate(input values.TransformInput) (values.Change, error) {
	return NewPipeline(input).Evaluate()
}

func (Transforms) Project(input values.RelationInput) (values.Relation, error) {
	return NewRelationPlan(input).Project()
}

func Evaluate(input values.TransformInput) (values.Change, error) {
	return NewPipeline(input).Evaluate()
}
func Project(input values.RelationInput) (values.Relation, error) {
	return NewRelationPlan(input).Project()
}
