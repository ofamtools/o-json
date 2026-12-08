// Package presentation projects immutable domain inputs to Ochazuke view nodes.
package presentation

import "ofam.dev/ochazuke/ui"

// Presentation is the stateless entry to the view projection.
type Presentation struct{}

func New() Presentation { return Presentation{} }

func (Presentation) Project(input ProjectionInput) ui.ViewNode {
	return NewProjection(input).Build()
}

// Project composes a page and its overlays using the common view projection.
func Project(input ProjectionInput) ui.ViewNode { return NewProjection(input).Build() }
