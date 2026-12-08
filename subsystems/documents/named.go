package documents

import (
	"context"

	"ofam.dev/o-json/subsystems/values"
)

var instances values.Named[*Documents]
var unregistered = Documents{engine: &engine{}}

func Register(name string, documents *Documents) error { return instances.Register(name, documents) }
func Get(name string) (*Documents, bool)               { return instances.Get(name) }
func Remove(name string) (*Documents, bool)            { return instances.Remove(name) }
func Keys() []string                                   { return instances.Keys() }

func defaultEntry() *Documents {
	entry, found := Get("default")
	if !found || entry == nil {
		entry = &unregistered
	}
	return entry
}

func Open(ctx context.Context, source values.Source) (values.Document, error) {
	return defaultEntry().Open(ctx, source)
}

func Apply(ctx context.Context, action DocumentAction) (values.Document, error) {
	return defaultEntry().Apply(ctx, action)
}

func Inspect(ref values.Ref) (values.Document, bool) { return defaultEntry().Inspect(ref) }
