package transforms

import (
	"strconv"
	"strings"

	"ofam.dev/o-json/subsystems/values"
)

func (e evaluator) dedupe(v Value, field string) (Value, error) {
	items, err := needArray(v, "dedupe")
	if err != nil {
		return Value{}, err
	}
	order := e.dedupeOrder(items, field)
	out := make([]Value, 0, len(order))
	for _, index := range order {
		out = append(out, items[index])
	}
	return arrayValue(out), nil
}

func (e evaluator) dedupeOrder(items []Value, field string) []int {
	path := Path{}
	if field != "" {
		path = mustPath(field)
	}
	seen := map[string]bool{}
	var out []int
	for i, item := range items {
		value, _ := path.FirstAt(item)
		key := e.canonicalKey(value)
		if !seen[key] {
			seen[key] = true
			out = append(out, i)
		}
	}
	return out
}

func (e evaluator) canonicalKey(v Value) string {
	switch v.Kind() {
	case values.ObjectKind:
		keys := sortedKeys(v)
		parts := make([]string, len(keys))
		for i, key := range keys {
			quoted, _ := e.json.Encode(stringValue(key))
			parts[i] = string(quoted) + ":" + e.canonicalKey(cell(v, key))
		}
		return "{" + strings.Join(parts, ",") + "}"
	case values.ArrayKind:
		items, _ := array(v)
		parts := make([]string, len(items))
		for i, item := range items {
			parts[i] = e.canonicalKey(item)
		}
		return "[" + strings.Join(parts, ",") + "]"
	case values.NumberKind:
		scalar, _ := v.Scalar()
		if n, err := scalar.Number().Float64(); err == nil {
			return "N:" + strconv.FormatFloat(n, 'g', -1, 64)
		}
		return "N:" + scalar.Number().String()
	default:
		raw, _ := e.json.Encode(v)
		return string(raw)
	}
}
