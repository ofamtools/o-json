package queries

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"ofam.dev/o-json/ext/jq"
	"ofam.dev/o-json/subsystems/formats"
	"ofam.dev/o-json/subsystems/values"
)

type engine struct {
	session *QuerySession
}

func newEngine(deps Dependencies) *engine {
	session := deps.Session
	if session == nil {
		session = NewQuerySession()
	}
	return &engine{session: session}
}

var errUnregistered = errors.New("default queries subsystem is not registered")

func (e *engine) Run(ctx context.Context, input values.QueryInput) (values.QueryResult, error) {
	if e.session == nil {
		return values.QueryResult{}, errUnregistered
	}
	token, runContext, ok := e.session.Begin(ctx, input)
	if !ok {
		return values.QueryResult{}, cancelled(ctx)
	}
	items, err := e.execute(runContext, input)
	result := makeResult(token, items, err)
	if !e.session.Accept(result) {
		return values.QueryResult{}, cancelled(ctx)
	}
	return result, err
}

func cancelled(ctx context.Context) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	return context.Canceled
}

func (e *engine) execute(ctx context.Context, input values.QueryInput) ([]values.Value, error) {
	out, err := jq.Run(ctx, jq.Invocation{Raw: input.Raw, Expression: input.Expression})
	if err != nil {
		return nil, err
	}
	return decodeStream(out.Stdout())
}

func decodeStream(raw string) ([]values.Value, error) {
	var items []values.Value
	for line := range strings.Lines(raw) {
		line = strings.TrimSpace(line)
		if line == "" {
			continue
		}
		value, err := formats.Decode(values.DecodeInput{Raw: line, Format: "json"})
		if err != nil {
			return items, fmt.Errorf("jq printed something that is not JSON: %w", err)
		}
		items = append(items, value.Value())
	}
	return items, nil
}

func makeResult(token values.RunToken, items []values.Value, err error) values.QueryResult {
	out := values.QueryOutcome{Token: token, Values: items}
	if err != nil {
		out.Diagnostic = values.NewDiagnostic(values.DiagnosticData{Message: err.Error()})
	}
	return values.NewQueryResult(out)
}

func (e *engine) Cancel(slot values.QuerySlot) bool {
	return e.session != nil && e.session.Cancel(slot)
}

func (e *engine) Generate(input values.RecipeInput) (string, error) {
	if e.session == nil {
		return "", errUnregistered
	}
	return NewJQPlan(input).Generate()
}
