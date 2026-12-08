package structure

import "ofam.dev/o-json/subsystems/values"

func Index(input StructureInput) ShapeIndex { return NewShapeIndex(input).Build() }

func Collect(input CollectionInput) values.MatchSet { return NewCollection(input).Matches() }
