package values

import "encoding/json"

// ValueKind identifies a JSON node without converting its scalar value.
type ValueKind uint8

const (
	NullKind ValueKind = iota
	BoolKind
	NumberKind
	StringKind
	ObjectKind
	ArrayKind
)

func (k ValueKind) String() string {
	switch k {
	case NullKind:
		return "null"
	case BoolKind:
		return "bool"
	case NumberKind:
		return "number"
	case StringKind:
		return "string"
	case ObjectKind:
		return "object"
	case ArrayKind:
		return "array"
	default:
		return "unknown"
	}
}

// ScalarInput supplies the payload for NewScalar. Number retains the parsed
// JSON token, including large integers and exponent notation.
type ScalarInput struct {
	Bool   bool
	Number json.Number
	String string
}

// Scalar carries the typed payload selected by a Value's kind.
type Scalar struct {
	boolean bool
	number  json.Number
	text    string
}

func NewScalar(input ScalarInput) Scalar {
	return Scalar{boolean: input.Bool, number: input.Number, text: input.String}
}

func (s Scalar) Bool() bool          { return s.boolean }
func (s Scalar) Number() json.Number { return s.number }
func (s Scalar) String() string      { return s.text }

type Field struct {
	Key   string
	Value Value
}

type ValueInput struct {
	Kind     ValueKind
	Scalar   Scalar
	Fields   []Field
	Elements []Value
}

// Value is an immutable ordered JSON node. Its zero value represents null.
type Value struct {
	kind     ValueKind
	scalar   Scalar
	children Children
}

func NewValue(input ValueInput) Value {
	switch input.Kind {
	case ObjectKind:
		return Value{kind: ObjectKind, children: objectChildren(input.Fields)}
	case ArrayKind:
		return Value{kind: ArrayKind, children: arrayChildren(input.Elements)}
	default:
		return Value{kind: input.Kind, scalar: input.Scalar}
	}
}

func (v Value) Kind() ValueKind    { return v.kind }
func (v Value) Children() Children { return v.children }

func (v Value) Scalar() (Scalar, bool) {
	return v.scalar, v.kind != ArrayKind && v.kind != ObjectKind
}

func (v Value) At(segment Segment) (Value, bool) {
	child, ok := v.children.lookup(segment)
	return child.Value(), ok
}

// Children is a sealed sequence in document order.
type Children struct {
	items   []Child
	indices map[string]int
}

func (c Children) ItemCount() int { return len(c.items) }
func (c Children) Empty() bool    { return len(c.items) == 0 }
func (c Children) At(index int) (Child, bool) {
	return itemAt(c.items, index)
}

func (c Children) lookup(segment Segment) (Child, bool) {
	if index, ok := segment.Index(); ok && c.indices == nil {
		return c.At(index)
	}
	if key, ok := segment.Key(); ok {
		if index, found := c.indices[key]; found {
			return c.At(index)
		}
	}
	return Child{}, false
}

type Child struct {
	segment Segment
	value   Value
}

func (c Child) Segment() Segment { return c.segment }
func (c Child) Value() Value     { return c.value }

func objectChildren(fields []Field) Children {
	items := make([]Child, 0, len(fields))
	indices := make(map[string]int, len(fields))
	for _, field := range fields {
		child := Child{segment: NewSegment(SegmentInput{Key: field.Key}), value: field.Value}
		if index, exists := indices[field.Key]; exists {
			items[index] = child
			continue
		}
		indices[field.Key] = len(items)
		items = append(items, child)
	}
	return Children{items: items, indices: indices}
}

func arrayChildren(elements []Value) Children {
	items := make([]Child, len(elements))
	for i, element := range elements {
		items[i] = Child{segment: NewSegment(SegmentInput{Kind: SegmentIndex, Index: i}), value: element}
	}
	return Children{items: items}
}

func itemAt[T any](items []T, index int) (T, bool) {
	if index < 0 || index >= len(items) {
		var zero T
		return zero, false
	}
	return items[index], true
}
