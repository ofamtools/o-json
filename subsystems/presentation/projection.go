package presentation

import (
	"slices"

	"ofam.dev/ochazuke/traits"
	"ofam.dev/ochazuke/ui"
)

// ProjectionInput supplies the same page content for each placement.
type ProjectionInput struct {
	Page     ui.ViewNode
	Overlays []ui.ViewNode
}

// Projection composes a page and its overlays without changing the inputs.
type Projection struct{ input ProjectionInput }

func NewProjection(input ProjectionInput) Projection { return Projection{input: input} }

func (p Projection) Build() ui.ViewNode {
	children := append([]ui.ViewNode{p.input.Page}, p.input.Overlays...)
	return collectionTraits(ui.ViewNode{ID: "root", Kind: ui.KindVStack, Children: children})
}

func collectionTraits(node ui.ViewNode) ui.ViewNode {
	switch node.Kind {
	case ui.KindTree, ui.KindTable, ui.KindPicker:
		node.Traits = withCollectionTraits(node.EffectiveTraits())
	}
	node.Children = slices.Clone(node.Children)
	for i, child := range node.Children {
		node.Children[i] = collectionTraits(child)
	}
	return node
}

func withCollectionTraits(existing []string) []string {
	out := slices.Clone(existing)
	for _, trait := range []string{traits.TraitNav, traits.TraitScroll, traits.TraitFilter, traits.TraitSelect} {
		if !slices.Contains(out, trait) {
			out = append(out, trait)
		}
	}
	return out
}
