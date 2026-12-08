package presentation

import (
	"ofam.dev/o-json/subsystems/values"
	"ofam.dev/ochazuke/ui"
)

// Trail is the root-to-leaf trail of a region's current location.
type Trail struct{ location values.Location }

func NewTrail(location values.Location) Trail { return Trail{location: location} }

func (t Trail) Crumbs() []ui.Crumb {
	path := t.location.Path()
	crumbs := make([]ui.Crumb, path.Depth()+1)
	crumbs[0].Label = "$"
	for i := range path.Depth() {
		segment, _ := path.At(i)
		crumbs[i+1].Label = segment.Text()
	}
	for i := range path.Depth() {
		crumbs[i].Command = "motion.left"
		crumbs[i].Args = map[string]any{"path": path.Prefix(i)}
	}
	return crumbs
}

func (t Trail) Apply(node *ui.ViewNode) { node.SetTrail(t.Crumbs()) }
