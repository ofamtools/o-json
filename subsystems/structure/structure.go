// Package structure indexes ordered JSON trees and collects concrete source paths.
package structure

import "ofam.dev/o-json/subsystems/values"

// Structure is the stateless subsystem entry.
type Structure struct{}

func New() Structure { return Structure{} }

func (Structure) Index(input StructureInput) ShapeIndex { return Index(input) }

func (Structure) Collect(input CollectionInput) values.MatchSet { return Collect(input) }

func Index(input StructureInput) ShapeIndex { return NewShapeIndex(input).Build() }

func Collect(input CollectionInput) values.MatchSet { return NewCollection(input).Matches() }
