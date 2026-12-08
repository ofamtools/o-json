package queries

import (
	"context"

	"ofam.dev/o-json/subsystems/values"
)

var instances = values.NewNamed[*Queries]()

func Register(name string, peer *Queries) error { return instances.Register(name, peer) }
func Get(name string) (*Queries, bool)          { return instances.Get(name) }
func Remove(name string) (*Queries, bool)       { return instances.Remove(name) }
func Keys() []string                            { return instances.Keys() }

func Run(ctx context.Context, input values.QueryInput) (values.QueryResult, error) {
	return defaultEntry().Run(ctx, input)
}

func Cancel(slot values.QuerySlot) bool { return defaultEntry().Cancel(slot) }

func Generate(input values.RecipeInput) (string, error) { return defaultEntry().Generate(input) }

func defaultEntry() *Queries {
	entry, found := Get("default")
	if !found || entry == nil {
		entry = unregistered
	}
	return entry
}

var unregistered = &Queries{engine: &engine{}}
