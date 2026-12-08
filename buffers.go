package main

import (
	"context"
	"errors"
	"fmt"

	"ofam.dev/o-json/subsystems/documents"
	"ofam.dev/o-json/subsystems/formats"
	"ofam.dev/o-json/subsystems/values"
)

var (
	ErrNoPath     = documents.ErrNoPath
	ErrReadOnly   = documents.ErrReadOnly
	ErrIncomplete = documents.ErrIncomplete
)

var SaveFormats = formats.SaveFormats()

// Snapshot is the compatibility view of a document history entry.
type Snapshot struct {
	Raw      string
	Pipeline []Operation
}

// Buffer adapts the document peer to the legacy app's view and operation types.
type Buffer struct {
	ID           int
	Path         string
	Name         string
	Dirty        bool
	Editable     bool
	RawText      string
	ParseErr     error
	Value        any
	Structure    *Schema
	JSONL        bool
	SourceFormat string
	Docs         []Document
	Extracted    bool
	Scan         ScanOptions
	DocSave      string
	Pipeline     []Operation
	Undo         []Snapshot
	Redo         []Snapshot

	document          *documents.Buffer
	previewGeneration uint64
	preview           any
	previewErr        error
}

func NewBuffer(path, raw string, editable bool) (*Buffer, error) {
	return NewBufferWithFormat(path, raw, "", editable)
}

func NewBufferWithFormat(path, raw, format string, editable bool) (*Buffer, error) {
	source := values.Source{Ref: documents.NewRef(), Path: path, Raw: raw, Format: format, Editable: editable}
	b := newLegacyBuffer(documents.NewBuffer(source, documents.ScanOptions{}), format)
	return b, b.ParseErr
}

func NewScratch() *Buffer {
	b, _ := NewBuffer("", "", true)
	return b
}

func OpenBuffer(path string, editable bool) (*Buffer, error) {
	return OpenBufferWithFormat(path, "", editable)
}

func OpenBufferWithFormat(path, format string, editable bool) (*Buffer, error) {
	source := values.Source{Ref: documents.NewRef(), Path: path, Format: format, Editable: editable}
	buffer, err := documents.OpenFile(context.Background(), source, documents.ScanOptions{})
	if err != nil {
		return nil, err
	}
	return newLegacyBuffer(buffer, format), nil
}

func newLegacyBuffer(buffer *documents.Buffer, format string) *Buffer {
	b := &Buffer{document: buffer, SourceFormat: NormalizeFormat(format)}
	b.sync()
	return b
}

func (b *Buffer) syncIntent() {
	b.document.AllowEditing(b.Editable)
	b.document.Retitle(b.Name)
	if b.Path != b.document.Path() {
		b.document.Retarget(b.Path)
	}
}

func (b *Buffer) sync() {
	state := b.document.State()
	b.Path, b.Name, b.Editable = b.document.Path(), b.document.Name(), b.document.Editable()
	b.RawText, b.Dirty, b.ParseErr = state.Raw(), b.document.Dirty(), legacyFormatError(state.Error())
	b.Pipeline, _ = state.Steps().([]Operation)
	b.Undo, b.Redo = historySnapshots(b.document.Past()), historySnapshots(b.document.Future())
	if b.ParseErr == nil {
		b.syncValue(state)
	}
}

func (b *Buffer) syncValue(state documents.WorkingState) {
	if state.Empty() {
		b.Value, b.Structure, b.JSONL, b.Docs, b.Extracted = nil, nil, false, nil, false
		return
	}
	parsed := legacyDocumentSet(state.Documents())
	b.Value, b.Structure = parsed.Value, InferSchema(parsed.Value)
	b.JSONL, b.Docs, b.Extracted = parsed.JSONL, parsed.Docs, parsed.Extracted
}

func historySnapshots(states []documents.WorkingState) []Snapshot {
	if len(states) == 0 {
		return nil
	}
	out := make([]Snapshot, len(states))
	for i, state := range states {
		steps, _ := state.Steps().([]Operation)
		out[i] = Snapshot{Raw: state.Raw(), Pipeline: steps}
	}
	return out
}

func (b *Buffer) SetRaw(raw string) {
	b.syncIntent()
	b.document.Type(raw)
	b.sync()
}

func (b *Buffer) ReplaceRaw(raw string) {
	b.syncIntent()
	b.document.ReplaceRaw(raw)
	b.sync()
}

func (b *Buffer) Revision() values.Revision                  { return b.document.Revision() }
func (b *Buffer) Remap(path values.Path) (values.Path, bool) { return b.document.Remap(path) }

func (b *Buffer) CommitChange(change values.Change) error {
	b.syncIntent()
	_, err := b.document.Commit(change)
	b.sync()
	return err
}

func (b *Buffer) BreakUndo() { b.document.BreakUndo() }

func (b *Buffer) Reformat(pretty bool) error {
	b.syncIntent()
	err := b.document.Reformat(pretty)
	b.sync()
	return err
}

func (b *Buffer) Apply(op Operation) error { return b.ApplySteps(op) }

func (b *Buffer) ApplySteps(ops ...Operation) error {
	if b.document.State().Empty() {
		return errors.New("nothing to transform: the buffer is empty")
	}
	if len(ops) == 0 {
		return nil
	}
	next := append([]Operation(nil), b.Pipeline...)
	for _, op := range ops {
		resolved, err := ResolveStep(b.Value, next, op)
		if err != nil {
			return err
		}
		next = append(next, resolved)
	}
	preview, err := ApplyPipeline(b.Value, next)
	if err != nil {
		return err
	}
	b.syncIntent()
	b.document.PreviewSteps(next)
	b.sync()
	b.previewGeneration, b.preview, b.previewErr = b.document.Generation(), preview, nil
	return nil
}

func (b *Buffer) UndoStep() bool {
	b.syncIntent()
	if b.document.Undo() {
		b.sync()
		return true
	}
	return false
}

func (b *Buffer) RedoStep() bool {
	b.syncIntent()
	if b.document.Redo() {
		b.sync()
		return true
	}
	return false
}

func (b *Buffer) push() { b.document.CaptureUndo() }

func (b *Buffer) parse(raw string) {
	b.syncIntent()
	b.document.Reparse(raw, b.Pipeline)
	b.sync()
}

func (b *Buffer) adoptScan(options ScanOptions, save string) {
	b.syncIntent()
	b.Scan, b.DocSave = options, save
	b.document.AdoptScan(formatScanOptions(options))
	b.Value, b.Structure, b.Docs, b.JSONL, b.Extracted = nil, nil, nil, false, false
	b.sync()
}

func errOffset(err error, raw string) int {
	var parseErr *ParseError
	if errors.As(err, &parseErr) {
		return min(max(parseErr.Offset, 0), len(raw))
	}
	return formats.ErrorOffset(err, raw)
}

func (b *Buffer) Status() string { return b.document.State().Status() }

func (b *Buffer) Preview() (any, error) {
	if len(b.Pipeline) == 0 {
		return b.Value, nil
	}
	gen := b.document.Generation()
	if b.previewGeneration != gen {
		b.preview, b.previewErr = ApplyPipeline(b.Value, b.Pipeline)
		b.previewGeneration = gen
	}
	return b.preview, b.previewErr
}

func (b *Buffer) Label() string {
	label := fmt.Sprintf("%d %s", b.ID, b.Name)
	if b.Dirty {
		label += " [+]"
	}
	if !b.Editable {
		label += " VIEW"
	}
	if len(b.Pipeline) > 0 {
		label += fmt.Sprintf(" (%d steps)", len(b.Pipeline))
	}
	return label
}

func FormatForPath(path string) string { return formats.InferSaveFormat(path) }

func (b *Buffer) FormatOffers() []string {
	out := []string{"pretty", "minified"}
	v, err := b.Preview()
	if err != nil || v == nil {
		return out
	}
	if _, ok := v.([]any); ok {
		out = append(out, "jsonl")
	}
	if len(TableRelation(v).Columns) > 0 {
		out = append(out, "csv", "tsv")
	}
	return out
}

func (b *Buffer) Save(path, format string) error {
	b.syncIntent()
	err := b.document.Save(context.Background(), documents.SaveInput{
		Path: path, Format: format, Splice: b.DocSave == "splice", Projection: len(b.Pipeline) > 0,
		Preview: b.nativePreview,
		Encode: func(value any, format string) ([]byte, error) {
			return encode(fromFormatValue(value), format)
		},
	})
	b.sync()
	return err
}

func (b *Buffer) nativePreview() (any, error) {
	value, err := b.Preview()
	return operationValue(value), err
}

func (b *Buffer) ExportRelation(path, format string, relation Relation) error {
	b.syncIntent()
	return b.document.Export(context.Background(), path, func() ([]byte, error) {
		if len(relation.Columns) == 0 {
			return nil, fmt.Errorf("%s needs rows: the table is empty", format)
		}
		if format != "csv" && format != "tsv" {
			return nil, fmt.Errorf("a table exports as csv or tsv, not %q", format)
		}
		table := formatTable(relation)
		return formats.EncodeRaw(nil, &table, format, false)
	})
}

func encode(value any, format string) ([]byte, error) {
	for _, name := range SaveFormats {
		if name == format {
			return EncodeFormat(value, format, false)
		}
	}
	return nil, formats.UnknownSaveFormat(format)
}

func atomicWrite(path string, data []byte) error {
	return documents.WriteFile(context.Background(), path, data)
}

func samePath(a, b string) bool { return documents.SameFile(a, b) }

type BufferRing struct{ ring documents.Ring[*Buffer] }

func (r *BufferRing) Add(b *Buffer)        { b.ID = r.ring.Add(b) }
func (r *BufferRing) Current() *Buffer     { return r.ring.Current() }
func (r *BufferRing) Get(id int) *Buffer   { return r.ring.Get(id) }
func (r *BufferRing) List() []*Buffer      { return r.ring.List() }
func (r *BufferRing) Switch(id int) bool   { return r.ring.Switch(id) }
func (r *BufferRing) Cycle(delta int) bool { return r.ring.Cycle(delta) }
func (r *BufferRing) Alternate() bool      { return r.ring.Alternate() }
