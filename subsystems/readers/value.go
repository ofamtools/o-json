package readers

import (
	"strconv"
	"strings"

	"ofam.dev/o-json/subsystems/values"
)

func elements(value values.Value) []values.Value {
	children := value.Children()
	out := make([]values.Value, 0, children.ItemCount())
	for i := range children.ItemCount() {
		child, _ := children.At(i)
		out = append(out, child.Value())
	}
	return out
}

func key(value values.Value, name string) values.Value {
	result, _ := lookupKey(value, name)
	return result
}

func lookupKey(value values.Value, name string) (values.Value, bool) {
	return value.At(values.NewSegment(values.SegmentInput{Kind: values.SegmentKey, Key: name}))
}

func scalarString(value values.Value) string {
	scalar, _ := value.Scalar()
	switch value.Kind() {
	case values.StringKind:
		return scalar.String()
	case values.NumberKind:
		return scalar.Number().String()
	case values.BoolKind:
		return strconv.FormatBool(scalar.Bool())
	default:
		return ""
	}
}

func emptyValue(value values.Value) bool {
	switch value.Kind() {
	case values.NullKind:
		return true
	case values.StringKind:
		return strings.TrimSpace(scalarString(value)) == ""
	case values.ArrayKind, values.ObjectKind:
		return value.Children().Empty()
	default:
		return false
	}
}

func extractTextValue(encode func(values.Value) ([]byte, error), value values.Value) string {
	switch value.Kind() {
	case values.NullKind, values.StringKind, values.NumberKind, values.BoolKind:
		return scalarString(value)
	case values.ArrayKind:
		var parts []string
		for _, item := range elements(value) {
			if text := blockText(encode, item); strings.TrimSpace(text) != "" {
				parts = append(parts, text)
			}
		}
		if len(parts) > 0 {
			return strings.Join(parts, "\n")
		}
	}
	raw, _ := encode(value)
	return string(raw)
}

func blockText(encode func(values.Value) ([]byte, error), item values.Value) string {
	switch item.Kind() {
	case values.StringKind:
		return scalarString(item)
	case values.ObjectKind:
		for _, name := range []string{"text", "thinking", "content", "summary"} {
			if text := extractTextValue(encode, key(item, name)); strings.TrimSpace(text) != "" {
				return text
			}
		}
	}
	return ""
}
