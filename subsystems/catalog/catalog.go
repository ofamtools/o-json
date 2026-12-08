// Package catalog loads, validates and publishes application definitions.
package catalog

import (
	"context"
	"io/fs"

	"ofam.dev/o-json/subsystems/values"
	"ofam.dev/ochazuke/core"
)

// Catalog publishes complete generations of the definition registry.
type Catalog struct {
	engine *engine
}

// Dependencies supplies the executable atomic command specifications.
type Dependencies struct {
	Atoms AtomicCatalog
}

// AtomicCatalog describes the generic operations available to definition
// instances. A definition uses the same atom key in any transport.
type AtomicCatalog map[string]core.CommandSpec

// ConfigSource identifies packaged and disk-backed records and supplies typed
// in-memory contributions for extension and MCP producers.
type ConfigSource struct {
	Packaged      fs.FS
	ConfigDir     string
	ReaderDirs    []string
	Contributions []DefinitionLayer
}

// DefinitionLayer contributes one JSON or JSONC document at an explicit
// priority. Ties are ordered by Source lexical order.
type DefinitionLayer struct {
	Source   string
	Priority int
	Data     []byte
}

// DefinitionChange changes properties of a single definition in one
// transaction. A nil property value is JSON null.
type DefinitionChange struct {
	Target     values.Ref     `json:"target"`
	Properties map[string]any `json:"properties"`
}

// New creates a registry with the supplied atomic command catalog.
func New(deps Dependencies) *Catalog {
	return &Catalog{engine: newEngine(deps.Atoms)}
}

// Load validates and publishes a complete set of definitions.
func (c *Catalog) Load(ctx context.Context, source ConfigSource) (Definitions, error) {
	return c.engine.Load(ctx, source)
}

// Resolve returns one effective definition.
func (c *Catalog) Resolve(key values.Ref) (Definition, bool) {
	return c.engine.Resolve(key)
}

// Apply validates a property edit, persists it and publishes the result.
func (c *Catalog) Apply(ctx context.Context, change DefinitionChange) (Definitions, error) {
	return c.engine.Apply(ctx, change)
}
