package values

import "io"

// Source describes the identity and opening input of a buffer.
type Source struct {
	Ref      Ref
	Path     string
	Name     string
	Raw      string
	Format   string
	Stream   io.Reader
	Editable bool
}

// DocumentData is the immutable publication of the source and its working state.
type DocumentData struct {
	Ref        Ref
	Revision   Revision
	Value      Value
	Diagnostic Diagnostic
	Path       string
	Name       string
	Raw        string
	Format     string
	Editable   bool
	Dirty      bool
	JSONL      bool
	Extracted  bool
	Empty      bool
}

// Document publishes a buffer's working state and last accepted value.
type Document struct {
	data DocumentData
}

func NewDocument(input DocumentData) Document { return Document{data: input} }
func (d Document) Ref() Ref                   { return d.data.Ref }
func (d Document) Revision() Revision         { return d.data.Revision }
func (d Document) Value() Value               { return d.data.Value }
func (d Document) Diagnostic() (Diagnostic, bool) {
	return d.data.Diagnostic, !d.data.Diagnostic.Empty()
}
func (d Document) Properties() DocumentData { return d.data }
func (d Document) Path() string             { return d.data.Path }
func (d Document) Name() string             { return d.data.Name }
func (d Document) Raw() string              { return d.data.Raw }
func (d Document) Format() string           { return d.data.Format }
func (d Document) Editable() bool           { return d.data.Editable }
func (d Document) Dirty() bool              { return d.data.Dirty }
func (d Document) Empty() bool              { return d.data.Empty }
func (d Document) JSONL() bool              { return d.data.JSONL }
func (d Document) Extracted() bool          { return d.data.Extracted }
