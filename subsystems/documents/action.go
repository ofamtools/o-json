package documents

import (
	"context"
	"fmt"

	"ofam.dev/o-json/subsystems/values"
)

type DocumentAction struct {
	Ref    values.Ref
	Kind   string
	Edit   Edit
	Change values.Change
	Save   SaveInput
}

func (a DocumentAction) apply(ctx context.Context, b *Buffer) (values.Document, error) {
	switch a.Kind {
	case "edit":
		return b.Edit(a.Edit)
	case "commit":
		return b.Commit(a.Change)
	case "undo":
		b.Undo()
	case "redo":
		b.Redo()
	case "save":
		return b.SnapshotAfterSave(ctx, a.Save)
	default:
		return b.Snapshot(), fmt.Errorf("unknown document transition %q", a.Kind)
	}
	return b.Snapshot(), nil
}

func (b *Buffer) SnapshotAfterSave(ctx context.Context, input SaveInput) (values.Document, error) {
	err := b.Save(ctx, input)
	return b.Snapshot(), err
}
