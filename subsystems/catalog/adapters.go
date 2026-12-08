package catalog

import (
	"fmt"
	"maps"
	"sync"

	"ofam.dev/o-json/subsystems/values"
	"ofam.dev/ochazuke/core"
)

// Adapters compiles and atomically publishes the typed lookup shared by config
// consumers. Its generation contains both executable atom descriptors and
// application definitions.
type Adapters struct {
	mu      sync.RWMutex
	atoms   AtomicCatalog
	current Definitions
}

func NewAdapters(atoms AtomicCatalog) *Adapters { return &Adapters{atoms: maps.Clone(atoms)} }

func (a *Adapters) ByKey(key values.Ref) (Definition, bool) {
	a.mu.RLock()
	defer a.mu.RUnlock()
	return a.current.ByKey(key)
}

func (a *Adapters) Keys() []values.Ref {
	a.mu.RLock()
	defer a.mu.RUnlock()
	rows := a.current.All()
	out := make([]values.Ref, len(rows))
	for i, row := range rows {
		out[i] = row.Key()
	}
	return out
}

func (a *Adapters) Compile(next Definitions) (Definitions, error) {
	withAtoms, err := addAtoms(next, a.atoms)
	if err != nil {
		return Definitions{}, err
	}
	if err := compileDefinitions(withAtoms); err != nil {
		return Definitions{}, err
	}
	return withAtoms, nil
}

func (a *Adapters) Publish(next Definitions) {
	a.mu.Lock()
	defer a.mu.Unlock()
	a.current = next
}

// Commands resolves a verb into its executable atomic steps, keeping the
// invocation arguments and substituting explicit $args.<name> references.
// A transport owns execution and supplies its normal command context.
func (d Definitions) Commands(command core.Command) ([]core.Command, error) {
	return d.commands(command, len(d.entries)+1)
}

func (d Definitions) commands(command core.Command, depth int) ([]core.Command, error) {
	if depth == 0 {
		return nil, fmt.Errorf("command cycle at %q", command.ID)
	}
	row, ok := d.commandDefinition(command.ID)
	if !ok {
		return nil, fmt.Errorf("unknown command %q", command.ID)
	}
	if row.Key().Kind == "atom" {
		return []core.Command{command}, nil
	}
	verb, err := readVerb(row)
	if err != nil {
		return nil, err
	}
	args := commandArgs(verb.Spec(), command.Args)
	if verb.Atom() != "" {
		command.ID, command.Args = verb.Atom(), args
		return []core.Command{command}, nil
	}
	var out []core.Command
	for _, step := range verb.Steps() {
		next := command
		next.ID = step.Command()
		next.Args = substituteArgs(step.Args(), args)
		atoms, err := d.commands(next, depth-1)
		if err != nil {
			return nil, err
		}
		out = append(out, atoms...)
	}
	return out, nil
}

func commandArgs(spec core.CommandSpec, args map[string]any) map[string]any {
	out := make(map[string]any, len(args)+len(spec.Params))
	for _, param := range spec.Params {
		if param.Default != nil {
			out[param.Name] = param.Default
		}
	}
	maps.Copy(out, args)
	return out
}

func (d Definitions) commandDefinition(id string) (Definition, bool) {
	if row, ok := d.ByKey(values.Ref{Kind: "verb", ID: id}); ok {
		return row, true
	}
	return d.ByKey(values.Ref{Kind: "atom", ID: id})
}
