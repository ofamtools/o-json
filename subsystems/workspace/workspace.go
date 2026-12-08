// Package workspace coordinates pane assignments, selection and host effects.
package workspace

import (
	"context"
	"ofam.dev/o-json/subsystems/values"
)

type Workspace struct{ engine *engine }

func New(deps Dependencies) *Workspace {
	return &Workspace{engine: newEngine(deps)}
}

func (w *Workspace) Start(ctx context.Context, launch Launch) error {
	return w.engine.Start(ctx, launch)
}

func (w *Workspace) Dispatch(ctx context.Context, input Input) (values.Snapshot, error) {
	return w.engine.Dispatch(ctx, input)
}

func (w *Workspace) Snapshot() values.Snapshot {
	return w.engine.Snapshot()
}
