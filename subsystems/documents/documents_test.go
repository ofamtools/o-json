package documents

import (
	"context"
	"errors"
	"path/filepath"
	"strings"
	"testing"

	"ofam.dev/o-json/subsystems/values"
)

func TestDocumentsSaveTransaction(t *testing.T) {
	path := filepath.Join(t.TempDir(), "data.json")
	var written []byte
	fail := true
	deps := Dependencies{
		Write: func(_ context.Context, _ string, data []byte) error {
			if fail {
				return errors.New("disk full")
			}
			written = append([]byte(nil), data...)
			return nil
		},
	}
	buf := newBuffer(values.Source{
		Ref: values.Ref{Kind: "buffer", ID: "1"}, Path: path, Raw: `{"a":1}`, Editable: true,
	}, deps)
	buf.Type(`{"a":2}`)
	if !buf.Dirty() {
		t.Fatal("buffer should be dirty after edit")
	}
	if err := buf.Save(context.Background(), SaveInput{}); err == nil {
		t.Fatal("expected injected write error")
	}
	if !buf.Dirty() {
		t.Fatal("buffer must stay dirty when write fails")
	}
	fail = false
	if err := buf.Save(context.Background(), SaveInput{}); err != nil {
		t.Fatalf("save failed: %v", err)
	}
	if buf.Dirty() {
		t.Fatal("buffer should be clean after successful save")
	}
	if string(written) != "{\"a\":2}\n" {
		t.Fatalf("written = %q, want trailing newline JSON", string(written))
	}
}

func TestCapturedSaveLeavesNewerEditDirty(t *testing.T) {
	path := filepath.Join(t.TempDir(), "data.json")
	var buf *Buffer
	var saved []byte
	deps := Dependencies{
		Write: func(_ context.Context, _ string, data []byte) error {
			saved = append([]byte(nil), data...)
			buf.Type(`{"a":3}`)
			return nil
		},
	}
	buf = newBuffer(values.Source{
		Ref: values.Ref{Kind: "buffer", ID: "1"}, Path: path, Raw: `{"a":1}`, Editable: true,
	}, deps)
	buf.Type(`{"a":2}`)
	if err := buf.Save(context.Background(), SaveInput{}); err != nil {
		t.Fatalf("save failed: %v", err)
	}
	if string(saved) != "{\"a\":2}\n" {
		t.Fatalf("saved bytes = %q, want pre-concurrent edit bytes", string(saved))
	}
	if !buf.Dirty() {
		t.Fatal("buffer must remain dirty when a newer edit lands during save")
	}
}

func TestSpliceRejectsChangedSource(t *testing.T) {
	raw := "header\n{\"a\": 1}\nfooter\n"
	ext := NewExtraction(SourceText{Raw: raw}, ScanOptions{Extract: ExtractAlways})
	if _, err := ext.Splice(EmbeddedEdit{Expected: raw + "drift", Value: map[string]any{"a": 2}}); err == nil || !strings.Contains(err.Error(), "changed") {
		t.Fatalf("expected changed-source error, got %v", err)
	}
	spliced, err := ext.Splice(EmbeddedEdit{Expected: raw, Value: map[string]any{"a": 2}})
	if err != nil {
		t.Fatalf("valid splice failed: %v", err)
	}
	if !strings.Contains(spliced, "header\n") || !strings.Contains(spliced, `"a":2`) || !strings.Contains(spliced, "\nfooter\n") {
		t.Fatalf("unexpected spliced result: %q", spliced)
	}
}

func TestCommitRemapsAcrossUndoRedo(t *testing.T) {
	buf := NewBuffer(values.Source{
		Ref: values.Ref{Kind: "buffer", ID: "1"}, Raw: `{"old":1}`, Editable: true,
	}, ScanOptions{})
	oldPath := (values.Path{}).Child(values.NewSegment(values.SegmentInput{Kind: values.SegmentKey, Key: "old"}))
	newPath := (values.Path{}).Child(values.NewSegment(values.SegmentInput{Kind: values.SegmentKey, Key: "renamed"}))
	nextVal := values.NewValue(values.ValueInput{
		Kind: values.ObjectKind,
		Fields: []values.Field{{
			Key:   "renamed",
			Value: values.NewValue(values.ValueInput{Kind: values.NumberKind, Scalar: values.NewScalar(values.ScalarInput{Number: "1"})}),
		}},
	})
	change := values.NewChange(values.ChangeInput{
		Base:  buf.Revision(),
		Value: nextVal,
		Remap: values.NewPathMap([]values.PathMapping{{From: oldPath, To: newPath}}),
	})
	if _, err := buf.Commit(change); err != nil {
		t.Fatalf("commit failed: %v", err)
	}
	got, ok := buf.Remap(oldPath)
	if !ok || !got.Equal(newPath) {
		t.Fatalf("commit remap = %v (%t), want %v", got, ok, newPath)
	}
	if !buf.Undo() {
		t.Fatal("expected undo to succeed")
	}
	got, ok = buf.Remap(newPath)
	if !ok || !got.Equal(oldPath) {
		t.Fatalf("undo inverse remap = %v (%t), want %v", got, ok, oldPath)
	}
	if !buf.Redo() {
		t.Fatal("expected redo to succeed")
	}
	got, ok = buf.Remap(oldPath)
	if !ok || !got.Equal(newPath) {
		t.Fatalf("redo remap = %v (%t), want %v", got, ok, newPath)
	}
}
