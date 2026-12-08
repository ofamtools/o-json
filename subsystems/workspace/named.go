package workspace

import (
	"context"

	"ofam.dev/o-json/subsystems/values"
)

var instances values.Named[*Workspace]

func Register(name string, peer *Workspace) error { return instances.Register(name, peer) }

func Get(name string) (*Workspace, bool)    { return instances.Get(name) }
func Remove(name string) (*Workspace, bool) { return instances.Remove(name) }
func Keys() []string                        { return instances.Keys() }

func Start(ctx context.Context, launch Launch) error { return defaultEntry().Start(ctx, launch) }
func Dispatch(ctx context.Context, input Input) (values.Snapshot, error) {
	return defaultEntry().Dispatch(ctx, input)
}
func Snapshot() values.Snapshot { return defaultEntry().Snapshot() }

var unregistered = Workspace{engine: &engine{}}

func defaultEntry() *Workspace {
	entry, found := Get("default")
	if !found || entry == nil {
		entry = &unregistered
	}
	return entry
}
