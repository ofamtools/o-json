package catalog

import (
	"context"
	"errors"

	"ofam.dev/o-json/subsystems/values"
)

var named = values.NewNamed[*Catalog]()
var unregistered = &Catalog{engine: &engine{unavailable: errors.New("default catalog is not registered")}}

func Register(name string, catalog *Catalog) error { return named.Register(name, catalog) }
func Get(name string) (*Catalog, bool)             { return named.Get(name) }
func Remove(name string) (*Catalog, bool)          { return named.Remove(name) }
func Keys() []string                               { return named.Keys() }

func defaultEntry() *Catalog {
	entry, found := Get("default")
	if !found || entry == nil {
		entry = unregistered
	}
	return entry
}

func Load(ctx context.Context, source ConfigSource) (Definitions, error) {
	return defaultEntry().Load(ctx, source)
}

func Resolve(key values.Ref) (Definition, bool) {
	return defaultEntry().Resolve(key)
}

func Apply(ctx context.Context, change DefinitionChange) (Definitions, error) {
	return defaultEntry().Apply(ctx, change)
}
