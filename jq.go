package main

import (
	"context"
	"sync"

	"ofam.dev/o-json/subsystems/queries"
	"ofam.dev/o-json/subsystems/values"
	"ofam.dev/ochazuke/core"
)

// JQResultCommand dispatches the completed jq effect.
const JQResultCommand = "jq.result"

// JQResult is the host view of one completed ordered query stream.
type JQResult struct {
	Slot       string
	Expression string
	Value      any
	Results    []any
	Err        error
	Token      values.RunToken
}

var registerDefaultQueries = sync.OnceValue(func() error {
	_, exists := queries.Get("default")
	if exists {
		return nil
	}
	return queries.Register("default", queries.New(queries.Dependencies{}))
})

// JQEffect runs expression against a legacy unscoped effect slot.
func JQEffect(slot, raw, expression string) core.AsyncEffect {
	return JQEffectFor(values.QueryInput{Slot: values.QuerySlot{Purpose: slot}, Raw: raw, Expression: expression})
}

// JQEffectFor captures query ownership before starting the asynchronous effect.
func JQEffectFor(input values.QueryInput) core.AsyncEffect {
	return core.AsyncEffect{Slot: input.Slot.Purpose, Command: JQResultCommand, Run: func(ctx context.Context) (any, error) {
		res, err := runQuery(ctx, input)
		items := legacyQueryValues(res)
		return JQResult{Slot: input.Slot.Purpose, Expression: input.Expression, Value: jqValue(items), Results: items, Err: err, Token: res.Token()}, err
	}}
}

func runQuery(ctx context.Context, input values.QueryInput) (values.QueryResult, error) {
	if err := registerDefaultQueries(); err != nil {
		return values.QueryResult{}, err
	}
	return queries.Run(ctx, input)
}

// RunJQ returns the single result, a list of several, or nil when there are none.
func RunJQ(ctx context.Context, raw, expression string) (any, error) {
	res, err := RunJQResults(ctx, raw, expression)
	if err != nil {
		return nil, err
	}
	return jqValue(res), nil
}

func jqValue(res []any) any {
	switch len(res) {
	case 0:
		return nil
	case 1:
		return res[0]
	default:
		return res
	}
}

// RunJQResults executes an independent CLI request and preserves each output.
func RunJQResults(ctx context.Context, raw, expression string) ([]any, error) {
	query := queries.New(queries.Dependencies{})
	result, err := query.Run(ctx, values.QueryInput{Raw: raw, Expression: expression})
	return legacyQueryValues(result), err
}

func legacyQueryValues(result values.QueryResult) []any {
	items := result.Values()
	if items.Empty() {
		return nil
	}
	out := make([]any, items.ItemCount())
	for i := range out {
		item, _ := items.At(i)
		out[i] = operationLegacyValue(item)
	}
	return out
}
