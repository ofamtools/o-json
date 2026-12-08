package workspace

import (
	"context"
	"io"

	"ofam.dev/o-json/subsystems/structure"
	"ofam.dev/o-json/subsystems/values"
)

// Dependencies supplies host-provided transports where the caller owns them.
type Dependencies struct {
	Session SessionSeed
	Copy    func(context.Context, string) error
}

type Capture struct {
	Tape, Video, Dir string
	Stdout, Stderr   io.Writer
}

type Launch struct {
	Model   any
	URL     string
	Capture *Capture
}

type ClipboardAction string

const (
	ClipboardRead    ClipboardAction = "read"
	ClipboardWrite   ClipboardAction = "write"
	ClipboardCanRead ClipboardAction = "can-read"
	ClipboardCanCopy ClipboardAction = "can-write"
)

type Clipboard struct {
	Action ClipboardAction
	Text   string
}

type Input struct {
	Panes        *PaneFrame
	Selection    *values.SelectionEvent
	Register     *values.Register
	Clipboard    Clipboard
	CheckBrowser bool
}

// PaneFrame uses actual region IDs. Companion identifies the particular Data
// region that shares Structure's coordinate space in this frame.
type PaneFrame struct {
	Assignments []PaneAssignment
	Focus       values.Ref
	Companion   values.PairScope
	Change      SourceChange
}

type PaneAssignment = values.PaneAssignment

type SessionSeed struct {
	Panes []PaneAssignment
}

type PathRemap = values.PathRemap

type SourceChange struct {
	Index structure.ShapeIndex
	Remap []PathRemap
}
