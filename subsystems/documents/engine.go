package documents

import (
	"context"
	"errors"
	"io"
	"strconv"
	"sync"
	"sync/atomic"

	file "ofam.dev/o-json/ext/fs"
	"ofam.dev/o-json/subsystems/values"
)

type engine struct {
	mu      sync.Mutex
	buffers map[values.Ref]*Buffer
	deps    Dependencies
}

var errUnregistered = errors.New("default documents is not registered")

func newEngine(deps Dependencies) *engine {
	if deps.Write == nil {
		deps.Write = WriteFile
	}
	return &engine{buffers: make(map[values.Ref]*Buffer), deps: deps}
}

var nextID atomic.Uint64

func NewRef() values.Ref {
	return values.Ref{Kind: "document", ID: strconv.FormatUint(nextID.Add(1), 10)}
}

func OpenFile(ctx context.Context, source values.Source, scan ScanOptions) (*Buffer, error) {
	return openFile(ctx, source, Dependencies{Write: WriteFile, Scan: scan})
}

func openFile(ctx context.Context, source values.Source, deps Dependencies) (*Buffer, error) {
	raw, err := ReadSource(ctx, source.Path, source.Stream)
	if file.Missing(err) && source.Stream == nil && source.Path != "-" {
		source.Editable = true
		return newBuffer(source, deps), nil
	}
	if err != nil {
		return nil, err
	}
	source.Raw = raw
	if source.Path == "-" {
		source.Path = ""
	}
	source.Stream = nil
	return newBuffer(source, deps), nil
}

func (e *engine) Open(ctx context.Context, source values.Source) (values.Document, error) {
	e.mu.Lock()
	defer e.mu.Unlock()
	buffer, err := e.openBuffer(ctx, source)
	if err != nil {
		return values.Document{}, err
	}
	return buffer.Snapshot(), nil
}

func (e *engine) openBuffer(ctx context.Context, source values.Source) (*Buffer, error) {
	if e.buffers == nil {
		return nil, errUnregistered
	}
	if source.Ref == (values.Ref{}) {
		source.Ref = NewRef()
	}
	if e.buffers[source.Ref] != nil {
		return nil, errors.New("document ref is already open")
	}
	buffer, err := openSource(ctx, source, e.deps)
	if err != nil {
		return nil, err
	}
	e.buffers[source.Ref] = buffer
	return buffer, nil
}

func openSource(ctx context.Context, source values.Source, deps Dependencies) (*Buffer, error) {
	if source.Path == "" && source.Stream == nil {
		return newBuffer(source, deps), ctx.Err()
	}
	return openFile(ctx, source, deps)
}

func (e *engine) Apply(ctx context.Context, action DocumentAction) (values.Document, error) {
	e.mu.Lock()
	defer e.mu.Unlock()
	if err := ctx.Err(); err != nil {
		return values.Document{}, err
	}
	if e.buffers == nil {
		return values.Document{}, errUnregistered
	}
	buffer := e.buffers[action.Ref]
	if buffer == nil {
		return values.Document{}, errors.New("document ref is not open")
	}
	return action.apply(ctx, buffer)
}

func (e *engine) Inspect(ref values.Ref) (values.Document, bool) {
	e.mu.Lock()
	defer e.mu.Unlock()
	if buffer := e.buffers[ref]; buffer != nil {
		return buffer.Snapshot(), true
	}
	return values.Document{}, false
}

// ReadSource reads a file or the injected input stream for "-".
func ReadSource(ctx context.Context, path string, stdin io.Reader) (string, error) {
	if path != "-" && path != "" {
		stdin = nil
	}
	if path == "-" && stdin == nil {
		return "", errors.New("no input stream")
	}
	raw, err := file.Read(ctx, path, stdin)
	return string(raw), err
}

type DirectoryEntry struct {
	name      string
	directory bool
}

func (e DirectoryEntry) Name() string { return e.name }
func (e DirectoryEntry) IsDir() bool  { return e.directory }

func ListDirectory(ctx context.Context, path string) ([]DirectoryEntry, error) {
	entries, err := file.List(ctx, path)
	if err != nil {
		return nil, err
	}
	result := make([]DirectoryEntry, len(entries))
	for i, entry := range entries {
		result[i] = DirectoryEntry{name: entry.Name(), directory: entry.IsDir()}
	}
	return result, nil
}

func EnsureDir(ctx context.Context, dir string) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	return file.EnsureDir(dir)
}

func WriteFile(ctx context.Context, path string, data []byte) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	return file.WriteAtomic(path, data)
}

func SameFile(a, b string) bool { return file.SamePath(a, b) }
