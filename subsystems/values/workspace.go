package values

// Register is the typed payload carried across yank and clipboard operations.
type Register struct {
	Text string
	Kind string
}

type TransportResult struct {
	text      string
	available bool
}

func NewTransportResult(text string, available bool) TransportResult {
	return TransportResult{text: text, available: available}
}

func (r TransportResult) Text() string    { return r.text }
func (r TransportResult) Available() bool { return r.available }

type PaneAssignment struct {
	Pane     Ref
	Source   Ref
	Revision Revision
}

// A prefix remap records surviving or removed source coordinates. The
// longest matching prefix wins.
type PathRemap struct {
	From, To Path
	Removed  bool
}
