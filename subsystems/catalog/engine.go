package catalog

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"path/filepath"
	"strings"
	"sync"

	configIO "ofam.dev/o-json/ext/config"
	"ofam.dev/o-json/subsystems/values"
)

const editsFile = "definition-edits.json"

type engine struct {
	mu          sync.Mutex
	adapters    *Adapters
	set         DefinitionSet
	editPath    string
	loaded      bool
	unavailable error
}

func newEngine(atoms AtomicCatalog) *engine {
	return &engine{adapters: NewAdapters(atoms)}
}

func (e *engine) Load(ctx context.Context, source ConfigSource) (Definitions, error) {
	if e.unavailable != nil {
		return Definitions{}, e.unavailable
	}
	e.mu.Lock()
	defer e.mu.Unlock()
	reader := sourceReader{}
	set, editPath, err := reader.read(ctx, source)
	if err != nil {
		return Definitions{}, err
	}
	next, err := e.compile(set)
	if err != nil {
		return Definitions{}, err
	}
	e.set, e.editPath, e.loaded = set, editPath, true
	e.adapters.Publish(next)
	return next, nil
}

func (e *engine) Resolve(key values.Ref) (Definition, bool) {
	if e.unavailable != nil {
		return Definition{}, false
	}
	return e.adapters.ByKey(key)
}

func (e *engine) Apply(ctx context.Context, change DefinitionChange) (Definitions, error) {
	if e.unavailable != nil {
		return Definitions{}, e.unavailable
	}
	e.mu.Lock()
	defer e.mu.Unlock()
	if !e.loaded {
		return Definitions{}, errors.New("load definitions before editing")
	}
	candidate, err := e.set.Edit(change).freeze()
	if err != nil {
		return Definitions{}, err
	}
	next, err := e.compile(candidate)
	if err != nil {
		return Definitions{}, err
	}
	if err := persistSet(ctx, e.editPath, candidate); err != nil {
		return Definitions{}, err
	}
	e.set = candidate
	e.adapters.Publish(next)
	return next, nil
}

func (e *engine) compile(set DefinitionSet) (Definitions, error) {
	next, err := set.Merge()
	if err != nil {
		return Definitions{}, err
	}
	return e.adapters.Compile(next)
}

func (s DefinitionSet) freeze() (DefinitionSet, error) {
	// Copy nested values supplied by an editor before publishing them.
	data, err := s.encodeEdits()
	if err != nil {
		return DefinitionSet{}, err
	}
	var edits []DefinitionChange
	if err := json.Unmarshal(data, &edits); err != nil {
		return DefinitionSet{}, err
	}
	s.edits = edits
	return s, nil
}

func persistSet(ctx context.Context, path string, set DefinitionSet) error {
	if path == "" {
		return ctx.Err()
	}
	data, err := set.encodeEdits()
	if err != nil {
		return err
	}
	return configIO.Persist(ctx, path, data)
}

func (input *sourceReader) read(ctx context.Context, source ConfigSource) (DefinitionSet, string, error) {
	layers := input.readPackaged(ctx, source.Packaged)
	layers = append(layers, input.readReaders(ctx, source.ReaderDirs)...)
	layers = append(layers, input.readUser(ctx, source.ConfigDir)...)
	layers = append(layers, input.readContributions(source.Contributions)...)
	if err := errors.Join(input.err, ctx.Err()); err != nil {
		return DefinitionSet{}, "", err
	}
	return newDefinitionSet(layers, input.edits, input.editPath), input.editPath, nil
}

type sourceReader struct {
	err      error
	edits    []DefinitionChange
	editPath string
}

func (r *sourceReader) readPackaged(ctx context.Context, source fs.FS) []definitionLayer {
	if source == nil {
		return nil
	}
	files, err := configIO.Read(ctx, source, "config")
	r.err = errors.Join(r.err, err)
	result := r.decode(files, "", 10)
	readers, err := configIO.Read(ctx, source, "readers")
	r.err = errors.Join(r.err, err)
	return append(result, r.decode(readers, "reader", 10)...)
}

func (r *sourceReader) readReaders(ctx context.Context, dirs []string) []definitionLayer {
	last := make(map[string]int, len(dirs))
	for i, dir := range dirs {
		last[filepath.Clean(dir)] = i
	}
	var result []definitionLayer
	for i, dir := range dirs {
		if dir == "" || last[filepath.Clean(dir)] != i {
			continue
		}
		files, err := configIO.ReadDir(ctx, dir)
		r.err = errors.Join(r.err, err)
		result = append(result, r.decode(files, "reader", 20+i)...)
	}
	return result
}

func (r *sourceReader) readUser(ctx context.Context, dir string) []definitionLayer {
	files, err := configIO.ReadDir(ctx, dir)
	r.err = errors.Join(r.err, err)
	if dir != "" {
		r.editPath = filepath.Join(dir, editsFile)
	}
	var out []definitionLayer
	for _, file := range files {
		if file.Path() == r.editPath {
			r.err = errors.Join(r.err, json.Unmarshal(file.Data(), &r.edits))
			continue
		}
		base := filepath.Base(file.Path())
		convention := strings.TrimSuffix(base, filepath.Ext(base))
		out = append(out, r.decodeLayer(DefinitionLayer{Source: file.Path(), Data: file.Data(), Priority: 100}, convention))
	}
	return out
}

func (r *sourceReader) readContributions(layers []DefinitionLayer) []definitionLayer {
	out := make([]definitionLayer, 0, len(layers))
	for _, layer := range layers {
		out = append(out, r.decodeLayer(layer, ""))
	}
	return out
}

func (r *sourceReader) decode(files []configIO.File, convention string, priority int) []definitionLayer {
	out := make([]definitionLayer, 0, len(files))
	for _, file := range files {
		out = append(out, r.decodeLayer(DefinitionLayer{Source: file.Path(), Data: file.Data(), Priority: priority}, convention))
	}
	return out
}

func (r *sourceReader) decodeLayer(layer DefinitionLayer, convention string) definitionLayer {
	decoded, err := decodeLayer(layer, convention)
	if err != nil {
		r.err = errors.Join(r.err, fmt.Errorf("definition source: %w", err))
	}
	return decoded
}
