package transforms

import (
	"fmt"
	"strconv"

	"ofam.dev/o-json/subsystems/values"
)

func eachRow(v Value, fn func(Object) (Object, error)) (Value, error) {
	if objectValue, ok := object(v); ok {
		out, err := fn(objectValue)
		return out.value(), err
	}
	if items, ok := array(v); ok {
		for i, item := range items {
			if row, ok := object(item); ok {
				out, err := fn(row)
				if err != nil {
					return Value{}, err
				}
				items[i] = out.value()
			}
		}
		return arrayValue(items), nil
	}
	return v, nil
}

func needArray(v Value, op string) ([]Value, error) {
	items, ok := array(v)
	if !ok {
		return nil, fmt.Errorf("%s needs an array, got %s", op, typeName(v))
	}
	return items, nil
}

// updatePath creates missing keys, pads indexed arrays and visits array and
// object values for wildcard segments, matching jq's update-assignment.
func updatePath(v Value, path Path, f func(Value) (Value, error)) (Value, error) {
	return updateAt(v, path, 0, f)
}

func updateAt(v Value, path Path, depth int, f func(Value) (Value, error)) (Value, error) {
	part, ok := path.At(depth)
	if !ok {
		return f(v)
	}
	next := func(x Value) (Value, error) { return updateAt(x, path, depth+1, f) }
	if _, index := part.Index(); index || part.IsWildcard() {
		if items, ok := array(v); ok || index && v.Kind() == values.NullKind {
			return updateElems(items, part, next)
		}
	}
	if fields, ok := object(v); ok {
		return updateFields(fields, part, next)
	}
	if key, isKey := part.Key(); isKey && v.Kind() == values.NullKind {
		value, err := next(Value{})
		return Object{{Key: key, Value: value}}.value(), err
	}
	return Value{}, indexError(v, part)
}

func updateElems(items []Value, part Segment, f func(Value) (Value, error)) (Value, error) {
	index, indexed := part.Index()
	for indexed && len(items) <= index {
		items = append(items, Value{})
	}
	for i := range items {
		if indexed && i != index {
			continue
		}
		value, err := f(items[i])
		if err != nil {
			return Value{}, err
		}
		items[i] = value
	}
	return arrayValue(items), nil
}

func updateFields(fields Object, part Segment, f func(Value) (Value, error)) (Value, error) {
	if part.IsWildcard() {
		for i, field := range fields {
			next, err := f(field.Value)
			if err != nil {
				return Value{}, err
			}
			fields[i].Value = next
		}
		return fields.value(), nil
	}
	key, ok := part.Key()
	if !ok {
		return Value{}, indexError(fields.value(), part)
	}
	cur, _ := fields.get(key)
	value, err := f(cur)
	return fields.set(key, value).value(), err
}

func indexError(v Value, part Segment) error {
	switch part.Kind() {
	case values.SegmentWildcard:
		return fmt.Errorf("cannot iterate over %s", typeName(v))
	case values.SegmentIndex:
		return fmt.Errorf("cannot index %s with a number", typeName(v))
	default:
		key, _ := part.Key()
		return fmt.Errorf("cannot index %s with %s", typeName(v), strconv.Quote(key))
	}
}

// Select returns the path's value, or an array for a wildcard path. Missing
// keys read as null, and wildcard steps visit arrays only.
func Select(root Value, path Path) Value {
	found := selectAt(nil, root, path, 0)
	if path.IsConcrete() {
		return found[0]
	}
	return arrayValue(found)
}

func selectAt(out []Value, v Value, path Path, depth int) []Value {
	part, ok := path.At(depth)
	if !ok {
		return append(out, v)
	}
	if part.IsWildcard() {
		items, _ := array(v)
		for _, item := range items {
			out = selectAt(out, item, path, depth+1)
		}
		return out
	}
	next, _ := v.At(part)
	return selectAt(out, next, path, depth+1)
}
