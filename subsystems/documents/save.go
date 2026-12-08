package documents

import (
	"context"
	"errors"
	"fmt"
	"path/filepath"
	"strings"
)

var (
	ErrNoPath     = errors.New("no file name: choose where to save")
	ErrReadOnly   = errors.New("read-only")
	ErrIncomplete = errors.New("incomplete JSON")
)

type SaveInput struct {
	Path       string
	Format     string
	Splice     bool
	Projection bool
	Preview    func() (any, error)
	Encode     func(value any, format string) ([]byte, error)
}

func (b *Buffer) Save(ctx context.Context, input SaveInput) error {
	if input.Path == "" {
		input.Path = b.source.Path
	}
	if err := b.validateSave(input.Path); err != nil {
		return err
	}
	if b.state.Documents().Extracted() && b.isOriginal(input.Path) {
		return b.saveEmbedded(ctx, input)
	}
	return b.saveValue(ctx, input)
}

func (b *Buffer) validateSave(path string) error {
	switch {
	case path == "":
		return ErrNoPath
	case b.state.Error() != nil:
		return fmt.Errorf("%w: %s: fix it or undo before saving", ErrIncomplete, b.state.Status())
	case b.state.Empty():
		return errors.New("the buffer is empty: nothing to save")
	default:
		return b.protectOriginal(path)
	}
}

func (b *Buffer) isOriginal(path string) bool {
	return b.origin != "" && SameFile(path, b.origin)
}

func (b *Buffer) protectOriginal(path string) error {
	if !b.source.Editable && b.isOriginal(path) {
		return fmt.Errorf("%w: %s is the original file: press ctrl+e to edit, or save under another name", ErrReadOnly, b.origin)
	}
	return nil
}

func (b *Buffer) saveValue(ctx context.Context, input SaveInput) error {
	if input.Format == "" {
		input.Format = inferSaveFormat(input.Path)
	}
	data, working, err := b.saveBytes(input)
	if err != nil {
		return err
	}
	ack := capturedSave(input.Path, working, data, b.state.Raw(), b.revision)
	if err := b.write(ctx, input.Path, []byte(data)); err != nil {
		return err
	}
	if b.source.Editable && !input.Projection && adoptsSave(input.Format) {
		b.acknowledge(ack, false)
	}
	return nil
}

func (b *Buffer) saveBytes(input SaveInput) (string, string, error) {
	raw := b.state.Raw()
	set := b.state.Documents()
	if !input.Projection && !set.Extracted() && (input.Format == "" || input.Format == "jsonl" && set.JSONL()) {
		if !strings.HasSuffix(raw, "\n") {
			return raw + "\n", raw, nil
		}
		return raw, raw, nil
	}
	format := input.Format
	if format == "" {
		format = "pretty"
	}
	data, err := b.encodePreview(input, format)
	return string(data), string(data), err
}

func (b *Buffer) previewValue(input SaveInput) (any, error) {
	if input.Preview != nil {
		return input.Preview()
	}
	return b.state.Documents().NativeValue(), nil
}

func (b *Buffer) encodePreview(input SaveInput, format string) ([]byte, error) {
	value, err := b.previewValue(input)
	if err != nil {
		return nil, err
	}
	if input.Encode != nil {
		return input.Encode(value, format)
	}
	return encodeValue(value, format, false)
}

func adoptsSave(format string) bool {
	switch format {
	case "csv", "tsv", "yaml", "toml", "md":
		return false
	default:
		return true
	}
}

func (b *Buffer) saveEmbedded(ctx context.Context, input SaveInput) error {
	if !input.Splice {
		return fmt.Errorf("%w: %s holds text around its JSON; documents.save is new, so it saves as a new JSON file", ErrNoPath, filepath.Base(input.Path))
	}
	if err := b.validateDiskSource(ctx, input.Path); err != nil {
		return err
	}
	value, err := b.previewValue(input)
	if err != nil {
		return err
	}
	text, err := b.state.Documents().splice(EmbeddedEdit{Expected: b.state.Raw(), Value: value})
	if err != nil {
		return err
	}
	ack := capturedSave(input.Path, text, text, b.state.Raw(), b.revision)
	if err := b.write(ctx, input.Path, []byte(text)); err != nil {
		return err
	}
	b.acknowledge(ack, true)
	return nil
}

func (b *Buffer) validateDiskSource(ctx context.Context, path string) error {
	raw, err := ReadSource(ctx, path, nil)
	if err != nil {
		return err
	}
	if !b.savepoint.MatchesDisk(raw) {
		return fmt.Errorf("%s changed on disk after opening", path)
	}
	return nil
}

func (b *Buffer) Saved(result Persisted) { b.acknowledge(result, false) }

func (b *Buffer) acknowledge(result Persisted, replace bool) {
	b.source.Path = result.Path()
	b.origin = result.Path()
	b.source.Name = bufferName(result.Path())
	b.savepoint.Acknowledge(result)
	if !result.MatchesWorking(b.state.Raw(), b.revision) {
		return
	}
	if replace {
		b.ReplaceRaw(result.Raw())
	} else if result.Raw() != b.state.Raw() {
		b.BreakUndo()
		b.Type(result.Raw())
		b.BreakUndo()
	}
}

// Export writes an already encoded projection without advancing the savepoint.
func (b *Buffer) Export(ctx context.Context, path string, encode func() ([]byte, error)) error {
	if path == "" {
		return ErrNoPath
	}
	if err := b.protectOriginal(path); err != nil {
		return err
	}
	data, err := encode()
	if err != nil {
		return err
	}
	return b.write(ctx, path, data)
}
