package transforms

import (
	"fmt"

	"ofam.dev/o-json/subsystems/values"
)

func unwind(v Value, field string, preserve bool) (Value, error) {
	path := mustPath(field)
	switch v.Kind() {
	case values.ObjectKind:
		out, err := unwindOne(v, path, preserve)
		return arrayValue(out), err
	case values.ArrayKind:
		return unwindArray(v, path, preserve)
	default:
		return Value{}, fmt.Errorf("unwind needs an object or array, got %s", typeName(v))
	}
}

func unwindArray(v Value, path Path, preserve bool) (Value, error) {
	var out []Value
	items, _ := array(v)
	for _, item := range items {
		if item.Kind() != values.ObjectKind {
			if preserve {
				out = append(out, item)
			}
			continue
		}
		rows, err := unwindOne(item, path, preserve)
		if err != nil {
			return Value{}, err
		}
		out = append(out, rows...)
	}
	return arrayValue(out), nil
}

func unwindOne(root Value, path Path, preserve bool) ([]Value, error) {
	value, ok := path.FirstAt(root)
	if !ok || value.Kind() == values.NullKind {
		if !preserve {
			return nil, nil
		}
		out, err := replaceFirst(root, path, Value{})
		if err != nil {
			out = root
		}
		return []Value{out}, nil
	}
	items, isArray := array(value)
	if !isArray {
		return []Value{root}, nil
	}
	if len(items) == 0 && preserve {
		items = []Value{{}}
	}
	out := make([]Value, 0, len(items))
	for _, item := range items {
		row, err := replaceFirst(root, path, item)
		if err != nil {
			return nil, err
		}
		out = append(out, row)
	}
	return out, nil
}

func replaceFirst(root Value, path Path, replacement Value) (Value, error) {
	part, ok := path.At(0)
	if !ok {
		return replacement, nil
	}
	rest := slicePath(path, 1)
	if key, keyed := part.Key(); keyed {
		return replaceKey(root, path, rest, key, replacement)
	}
	items, _ := array(root)
	index, indexed := part.Index()
	if !indexed {
		index = firstMatchingIndex(items, rest)
	}
	if index < 0 || index >= len(items) {
		return Value{}, fmt.Errorf("path %s not found", path)
	}
	child, err := replaceFirst(items[index], rest, replacement)
	items[index] = child
	return arrayValue(items), err
}

func replaceKey(root Value, path, rest Path, key string, replacement Value) (Value, error) {
	fields, isObject := object(root)
	child, exists := fields.get(key)
	if !isObject || !exists && !rest.IsRoot() {
		return Value{}, fmt.Errorf("path %s not found", path)
	}
	next, err := replaceFirst(child, rest, replacement)
	return fields.set(key, next).value(), err
}

func firstMatchingIndex(items []Value, rest Path) int {
	for i, item := range items {
		if _, ok := rest.FirstAt(item); ok {
			return i
		}
	}
	return -1
}
