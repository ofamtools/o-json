// Package documents manages open sources and their working history.
package documents

import (
	"context"

	"ofam.dev/o-json/subsystems/values"
)

type Dependencies struct {
	Write func(context.Context, string, []byte) error
	Scan  ScanOptions
}

type Documents struct{ engine *engine }

func New(deps Dependencies) *Documents {
	return &Documents{engine: newEngine(deps)}
}

func (d *Documents) Open(ctx context.Context, source values.Source) (values.Document, error) {
	return d.engine.Open(ctx, source)
}

func (d *Documents) Apply(ctx context.Context, action DocumentAction) (values.Document, error) {
	return d.engine.Apply(ctx, action)
}

func (d *Documents) Inspect(ref values.Ref) (values.Document, bool) {
	return d.engine.Inspect(ref)
}
