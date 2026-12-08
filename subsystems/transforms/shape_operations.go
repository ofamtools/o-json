package transforms

import (
	"fmt"

	"ofam.dev/o-json/subsystems/values"
)

func (e evaluator) arrayToObject(v Value, field Path) (Value, error) {
	a, err := needArray(v, "array-object")
	if err != nil {
		return Value{}, err
	}
	out := Object{}
	seen := map[string]int{}
	for i, item := range a {
		k := Select(item, field)
		switch k.Kind() {
		case values.StringKind, values.NumberKind, values.BoolKind:
		default:
			return Value{}, fmt.Errorf("array-object: element %d has no usable %s key", i, field)
		}
		key := e.stringify(k)
		if j, dup := seen[key]; dup {
			return Value{}, fmt.Errorf("array-object: duplicate key %q (elements %d and %d)", key, j, i)
		}
		seen[key] = i
		out = append(out, Field{Key: key, Value: item})
	}
	return out.value(), nil
}

func objectToArray(v Value, name string) (Value, error) {
	o, ok := object(v)
	if !ok {
		return Value{}, fmt.Errorf("object-array needs an object, got %s", typeName(v))
	}
	out := make([]Value, 0, len(o))
	for _, f := range o {
		row := Object{{Key: name, Value: stringValue(f.Key)}}
		if inner, ok := object(f.Value); ok {
			if inner.index(name) >= 0 {
				return Value{}, fmt.Errorf("object-array: key column %q collides with a field of %q", name, f.Key)
			}
			row = append(row, inner...)
		} else if name == "value" {
			return Value{}, fmt.Errorf("object-array: key column \"value\" collides with the value of %q", f.Key)
		} else {
			row = append(row, Field{Key: "value", Value: f.Value})
		}
		out = append(out, row.value())
	}
	return arrayValue(out), nil
}

func objectValues(v Value) (Value, error) {
	o, ok := object(v)
	if !ok {
		return Value{}, fmt.Errorf("object-values needs an object, got %s", typeName(v))
	}
	out := make([]Value, len(o))
	for i, f := range o {
		out[i] = f.Value
	}
	return arrayValue(out), nil
}

func objectKeys(v Value) (Value, error) {
	o, ok := object(v)
	if !ok {
		return Value{}, fmt.Errorf("object-keys needs an object, got %s", typeName(v))
	}
	out := make([]Value, len(o))
	for i, f := range o {
		out[i] = stringValue(f.Key)
	}
	return arrayValue(out), nil
}

// hoistFields lifts keys out of the nested object at childKey into its parent
// object. When fields is empty, every key of childKey is splatted into the
// parent and childKey is removed.
func hoistFields(v Value, childKey string, fields []string) (Value, error) {
	return eachRow(v, func(o Object) (Object, error) {
		ci := o.index(childKey)
		if ci < 0 {
			return o, nil
		}
		child, ok := object(o[ci].Value)
		if !ok {
			return o, nil
		}
		if len(fields) == 0 {
			out := append(append(Object{}, o[:ci]...), o[ci+1:]...)
			for _, f := range child {
				out = out.set(f.Key, f.Value)
			}
			return out, nil
		}
		lift := map[string]bool{}
		for _, k := range fields {
			lift[k] = true
		}
		rem := Object{}
		for _, f := range child {
			if !lift[f.Key] {
				rem = append(rem, f)
			}
		}
		out := append(Object{}, o...)
		if len(rem) == 0 {
			out = append(out[:ci], out[ci+1:]...)
		} else {
			out[ci].Value = rem.value()
		}
		for _, k := range fields {
			if val, exists := child.get(k); exists {
				out = out.set(k, val)
			}
		}
		return out, nil
	})
}

// nestFields moves the named keys of an object into a child object at
// targetKey, merging into an existing sibling object or creating a new one.
func nestFields(v Value, targetKey string, fields []string) (Value, error) {
	moveSet := map[string]bool{}
	for _, k := range fields {
		moveSet[k] = true
	}
	return eachRow(v, func(o Object) (Object, error) {
		base := Object{}
		if !moveSet[targetKey] {
			if existing, exists := o.get(targetKey); exists && existing.Kind() != values.NullKind {
				obj, ok := object(existing)
				if !ok {
					return nil, fmt.Errorf("nest: target %q is %s, not an object", targetKey, typeName(existing))
				}
				base = append(Object{}, obj...)
			}
		}
		for _, k := range fields {
			if val, exists := o.get(k); exists {
				base = base.set(k, val)
			}
		}
		out := Object{}
		for _, f := range o {
			if !moveSet[f.Key] {
				out = append(out, f)
			}
		}
		return out.set(targetKey, base.value()), nil
	})
}
