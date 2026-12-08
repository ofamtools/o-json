package workspace

import "ofam.dev/o-json/subsystems/values"

// Viewport records the semantic target. The consumer resolves a visible row
// and supplies its selection to the framework viewport.
type Viewport struct {
	pane   values.Ref
	target values.RowIdentity
	has    bool
}

func NewViewport(pane values.Ref) *Viewport { return &Viewport{pane: pane} }

func (v *Viewport) Reveal(target values.RowIdentity) {
	v.target, v.has = target, target.HasSource()
}

func (v *Viewport) Clear() {
	v.target, v.has = values.RowIdentity{}, false
}

func (v *Viewport) Target() (values.RowIdentity, bool) { return v.target, v.has }
