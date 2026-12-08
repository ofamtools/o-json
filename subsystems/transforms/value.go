package transforms

import (
	"encoding/json"

	"ofam.dev/o-json/subsystems/values"
)

type Value = values.Value
type Path = values.Path
type Segment = values.Segment
type Step = values.Step
type Field = values.Field

type Object []Field

func (o Object) value() Value {
	return values.NewValue(values.ValueInput{Kind: values.ObjectKind, Fields: o})
}

func (o Object) index(key string) int {
	for i, f := range o {
		if f.Key == key {
			return i
		}
	}
	return -1
}

func (o Object) get(key string) (Value, bool) {
	if i := o.index(key); i >= 0 {
		return o[i].Value, true
	}
	return Value{}, false
}

func (o Object) set(key string, value Value) Object {
	out := make(Object, len(o), len(o)+1)
	copy(out, o)
	if i := o.index(key); i >= 0 {
		out[i].Value = value
		return out
	}
	return append(out, Field{Key: key, Value: value})
}

func object(v Value) (Object, bool) {
	if v.Kind() != values.ObjectKind {
		return nil, false
	}
	children := v.Children()
	out := make(Object, children.ItemCount())
	for i := range out {
		child, _ := children.At(i)
		key, _ := child.Segment().Key()
		out[i] = Field{Key: key, Value: child.Value()}
	}
	return out, true
}

func array(v Value) ([]Value, bool) {
	if v.Kind() != values.ArrayKind {
		return nil, false
	}
	children := v.Children()
	out := make([]Value, children.ItemCount())
	for i := range out {
		child, _ := children.At(i)
		out[i] = child.Value()
	}
	return out, true
}

func arrayValue(items []Value) Value {
	return values.NewValue(values.ValueInput{Kind: values.ArrayKind, Elements: items})
}

func stringValue(text string) Value {
	return values.NewValue(values.ValueInput{Kind: values.StringKind, Scalar: values.NewScalar(values.ScalarInput{String: text})})
}

func numberValue(number json.Number) Value {
	return values.NewValue(values.ValueInput{Kind: values.NumberKind, Scalar: values.NewScalar(values.ScalarInput{Number: number})})
}

func boolValue(flag bool) Value {
	return values.NewValue(values.ValueInput{Kind: values.BoolKind, Scalar: values.NewScalar(values.ScalarInput{Bool: flag})})
}

func keySegment(key string) Segment {
	return values.NewSegment(values.SegmentInput{Kind: values.SegmentKey, Key: key})
}

func indexSegment(index int) Segment {
	return values.NewSegment(values.SegmentInput{Kind: values.SegmentIndex, Index: index})
}

func wildcardSegment() Segment {
	return values.NewSegment(values.SegmentInput{Kind: values.SegmentWildcard})
}

func typeName(v Value) string {
	switch v.Kind() {
	case values.NullKind:
		return "null"
	case values.BoolKind:
		return "bool"
	case values.StringKind:
		return "string"
	case values.ArrayKind:
		return "array"
	case values.ObjectKind:
		return "object"
	default:
		return "number"
	}
}

func cell(v Value, name string) Value {
	out, _ := v.At(keySegment(name))
	return out
}

func mustPath(text string) Path {
	p, err := values.ParsePath(text)
	if err != nil {
		panic(err)
	}
	return p
}

func concatPath(p, q Path) Path {
	for i := range q.Depth() {
		part, _ := q.At(i)
		p = p.Child(part)
	}
	return p
}

func slicePath(p Path, offset int) Path {
	var out Path
	for i := offset; i < p.Depth(); i++ {
		part, _ := p.At(i)
		out = out.Child(part)
	}
	return out
}
