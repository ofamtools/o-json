package documents

import (
	"context"
	"errors"
	"fmt"
	"path/filepath"
	"strings"

	"ofam.dev/o-json/subsystems/formats"
	"ofam.dev/o-json/subsystems/values"
)

type Edit struct{ Raw string }

type Buffer struct {
	write      func(context.Context, string, []byte) error
	source     values.Source
	origin     string
	state      WorkingState
	revision   values.Revision
	history    History
	savepoint  *Savepoint
	scan       ScanOptions
	typing     bool
	generation uint64
	remap      func(values.Path) (values.Path, bool)
}

func NewBuffer(source values.Source, scan ScanOptions) *Buffer {
	return newBuffer(source, Dependencies{Write: WriteFile, Scan: scan})
}

func newBuffer(source values.Source, deps Dependencies) *Buffer {
	source.Format = normalizeFormat(source.Format)
	if source.Name == "" {
		source.Name = bufferName(source.Path)
	}
	revision := values.NewRevision(source.Ref, 0)
	buffer := &Buffer{
		source: source, origin: source.Path, scan: deps.Scan, revision: revision, write: deps.Write,
		savepoint: NewSavepoint(NewPersisted(source.Path, source.Raw, source.Raw, revision)),
	}
	buffer.parse(source.Raw)
	return buffer
}

func bufferName(path string) string {
	if path == "" {
		return "[No Name]"
	}
	return filepath.Base(path)
}

func (b *Buffer) State() WorkingState       { return b.state }
func (b *Buffer) Revision() values.Revision { return b.revision }
func (b *Buffer) Generation() uint64        { return b.generation }
func (b *Buffer) Path() string              { return b.source.Path }
func (b *Buffer) Name() string              { return b.source.Name }
func (b *Buffer) Editable() bool            { return b.source.Editable }
func (b *Buffer) Dirty() bool               { return b.savepoint.Dirty(b.state.Raw()) }
func (b *Buffer) CanUndo() bool             { return b.history.CanUndo() }
func (b *Buffer) CanRedo() bool             { return b.history.CanRedo() }
func (b *Buffer) Past() []WorkingState      { return b.history.Past() }
func (b *Buffer) Future() []WorkingState    { return b.history.Future() }

func (b *Buffer) Snapshot() values.Document {
	set := b.state.Documents()
	return values.NewDocument(values.DocumentData{
		Ref: b.source.Ref, Revision: b.revision, Value: set.Value(),
		Diagnostic: b.state.Diagnostic(), Path: b.source.Path, Name: b.source.Name,
		Raw: b.state.Raw(), Format: b.source.Format, Editable: b.source.Editable,
		Dirty: b.Dirty(), JSONL: set.JSONL(), Extracted: set.Extracted(), Empty: b.state.Empty(),
	})
}

func (b *Buffer) Remap(path values.Path) (values.Path, bool) {
	if b.remap == nil {
		return values.Path{}, false
	}
	return b.remap(path)
}

func (b *Buffer) Edit(input Edit) (values.Document, error) {
	b.Type(input.Raw)
	return b.Snapshot(), b.state.Error()
}

func (b *Buffer) Type(raw string) {
	if raw == b.state.Raw() {
		return
	}
	if !b.typing {
		b.history.Push(b.state, nil)
		b.typing = true
	}
	b.history.clearRedo()
	b.parse(raw)
}

func (b *Buffer) BreakUndo() { b.typing = false }

// ReplaceRaw commits an explicit replacement as one unit and clears its preview.
func (b *Buffer) ReplaceRaw(raw string) {
	b.replaceRaw(raw, nil, nil)
}

func (b *Buffer) replaceRaw(raw string, steps any, change *values.Change) {
	b.BreakUndo()
	if raw != b.state.Raw() || b.state.Steps() != nil {
		b.history.Push(b.state, change)
	}
	b.state = b.state.withSteps(steps)
	b.parse(raw)
}

func (b *Buffer) Commit(change values.Change) (values.Document, error) {
	if !b.revision.Equal(change.Base()) {
		return b.Snapshot(), errors.New("document changed while the edit was being prepared")
	}
	if b.state.Error() != nil {
		return b.Snapshot(), b.state.Error()
	}
	data, err := formats.Encode(values.EncodeInput{Value: change.Value(), Format: b.reformatCodec(true)})
	if err != nil {
		return b.Snapshot(), err
	}
	b.replaceRaw(string(data), nil, &change)
	b.remap = change.Remap
	return b.Snapshot(), nil
}

func (b *Buffer) PreviewSteps(steps any) {
	b.BreakUndo()
	b.history.Push(b.state, nil)
	b.state = b.state.withSteps(steps)
	b.revision = b.revision.Next()
	b.remap = nil
	b.generation++
}

func (b *Buffer) Undo() bool {
	state, change, ok := b.history.Undo(b.state)
	return b.restore(state, change, ok, true)
}
func (b *Buffer) Redo() bool {
	state, change, ok := b.history.Redo(b.state)
	return b.restore(state, change, ok, false)
}

func (b *Buffer) restore(state WorkingState, change *values.Change, ok, inverse bool) bool {
	b.BreakUndo()
	if !ok {
		return false
	}
	b.state = state
	b.revision = b.revision.Next()
	b.generation++
	b.remap = nil
	if change != nil {
		if inverse {
			b.remap = change.InverseRemap
		} else {
			b.remap = change.Remap
		}
	}
	return true
}

// AdoptScan replaces the scan policy and reindexes the same raw source.
func (b *Buffer) AdoptScan(options ScanOptions) {
	b.scan = options
	raw := b.state.Raw()
	b.state = WorkingState{steps: b.state.Steps()}
	b.parse(raw)
}

func (b *Buffer) parse(raw string) {
	b.state = b.state.parse(SourceText{Raw: raw, Format: b.source.Format}, b.scan)
	b.generation++
	b.remap = nil
	if b.state.Error() == nil {
		b.revision = b.revision.Next()
	}
}

func (b *Buffer) Reformat(pretty bool) error {
	if b.state.Error() != nil {
		return fmt.Errorf("%w: %s", ErrIncomplete, b.state.Status())
	}
	if b.state.Empty() {
		return nil
	}
	data, err := formats.Encode(values.EncodeInput{Value: b.state.Documents().Value(), Format: b.reformatCodec(pretty), Pretty: pretty})
	if err != nil {
		return err
	}
	b.BreakUndo()
	b.Type(strings.TrimSuffix(string(data), "\n"))
	b.BreakUndo()
	return nil
}

func (b *Buffer) reformatCodec(pretty bool) string {
	if b.state.Documents().JSONL() {
		return "jsonl"
	}
	if pretty {
		return "pretty"
	}
	return "minified"
}

func (b *Buffer) Retarget(path string)       { b.source.Path = path }
func (b *Buffer) Retitle(name string)        { b.source.Name = name }
func (b *Buffer) AllowEditing(editable bool) { b.source.Editable = editable }

// CaptureUndo and Reparse let legacy callers publish an existing atomic edit.
func (b *Buffer) CaptureUndo() { b.history.Push(b.state, nil) }

func (b *Buffer) Reparse(raw string, steps any) {
	b.state = b.state.withSteps(steps)
	b.parse(raw)
}
