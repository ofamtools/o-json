// Package queries owns jq runs, their cancellation, and portable jq synthesis.
package queries

import (
	"context"

	"ofam.dev/o-json/subsystems/values"
)

type Queries struct {
	engine *engine
}

// Dependencies carries explicit run ownership. A nil session starts an isolated one.
type Dependencies struct {
	Session *QuerySession
}

func New(deps Dependencies) *Queries {
	return &Queries{engine: newEngine(deps)}
}

func (q *Queries) Run(ctx context.Context, input values.QueryInput) (values.QueryResult, error) {
	return q.engine.Run(ctx, input)
}

func (q *Queries) Cancel(slot values.QuerySlot) bool { return q.engine.Cancel(slot) }

func (q *Queries) Generate(input values.RecipeInput) (string, error) { return q.engine.Generate(input) }
