package formats

import (
	"encoding/json"
	"sort"
	"strconv"

	"ofam.dev/o-json/subsystems/values"
)

// ValueOf seals native codec output as an immutable ordered value.
func ValueOf(value any) values.Value {
	switch value := value.(type) {
	case values.Value:
		return value
	case Object:
		fields := make([]values.Field, len(value))
		for i, field := range value {
			fields[i] = values.Field{Key: field.Key(), Value: ValueOf(field.Value())}
		}
		return values.NewValue(values.ValueInput{Kind: values.ObjectKind, Fields: fields})
	case []any:
		array := make([]values.Value, len(value))
		for i, item := range value {
			array[i] = ValueOf(item)
		}
		return values.NewValue(values.ValueInput{Kind: values.ArrayKind, Elements: array})
	case map[string]any:
		return ValueOf(orderedMap(value))
	default:
		return scalarValue(value)
	}
}

func orderedMap(input map[string]any) Object {
	keys := make([]string, 0, len(input))
	for key := range input {
		keys = append(keys, key)
	}
	sort.Strings(keys)
	object := make(Object, len(keys))
	for i, key := range keys {
		object[i] = NewField(key, input[key])
	}
	return object
}

func scalarValue(value any) values.Value {
	var kind values.ValueKind
	var scalar values.ScalarInput
	switch value := value.(type) {
	case string:
		kind, scalar.String = values.StringKind, value
	case bool:
		kind, scalar.Bool = values.BoolKind, value
	case json.Number:
		kind, scalar.Number = values.NumberKind, value
	case int:
		kind, scalar.Number = values.NumberKind, json.Number(strconv.Itoa(value))
	case float64:
		kind, scalar.Number = values.NumberKind, json.Number(strconv.FormatFloat(value, 'g', -1, 64))
	}
	return values.NewValue(values.ValueInput{Kind: kind, Scalar: values.NewScalar(scalar)})
}

// NativeValue opens an immutable value as a detached ordered codec tree.
func NativeValue(value values.Value) any {
	switch value.Kind() {
	case values.ObjectKind:
		return nativeObject(value.Children())
	case values.ArrayKind:
		children := value.Children()
		array := make([]any, children.ItemCount())
		for i := range array {
			child, _ := children.At(i)
			array[i] = NativeValue(child.Value())
		}
		return array
	default:
		return nativeScalar(value)
	}
}

func nativeObject(children values.Children) Object {
	object := make(Object, children.ItemCount())
	for i := range object {
		child, _ := children.At(i)
		key, _ := child.Segment().Key()
		object[i] = NewField(key, NativeValue(child.Value()))
	}
	return object
}

func nativeScalar(value values.Value) any {
	scalar, _ := value.Scalar()
	switch value.Kind() {
	case values.BoolKind:
		return scalar.Bool()
	case values.NumberKind:
		return scalar.Number()
	case values.StringKind:
		return scalar.String()
	default:
		return nil
	}
}
