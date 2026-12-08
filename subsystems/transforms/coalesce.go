package transforms

import (
	"strings"

	"ofam.dev/o-json/subsystems/values"
)

func coalesce(v Value, fields []string, name string) (Value, error) {
	paths := make([]Path, len(fields))
	for i, field := range fields {
		paths[i] = mustPath(field)
	}
	return eachRow(v, func(o Object) (Object, error) {
		root := o.value()
		for _, path := range paths {
			if value, ok := path.FirstAt(root); ok && !emptyValue(value) {
				return o.set(name, value), nil
			}
		}
		return o.set(name, Value{}), nil
	})
}

func emptyValue(v Value) bool {
	switch v.Kind() {
	case values.NullKind:
		return true
	case values.StringKind:
		return strings.TrimSpace(scalarText(v)) == ""
	case values.ArrayKind, values.ObjectKind:
		return v.Children().Empty()
	default:
		return false
	}
}
