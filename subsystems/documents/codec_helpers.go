package documents

import (
	"encoding/json"
	"errors"
	"path/filepath"
	"slices"
	"strconv"
	"strings"

	"ofam.dev/o-json/subsystems/formats"
	"ofam.dev/o-json/subsystems/values"
)

var errEmptyInput = errors.New("empty input")

func normalizeFormat(name string) string {
	switch strings.ToLower(strings.TrimSpace(name)) {
	case "yml":
		return "yaml"
	case "ndjson":
		return "jsonl"
	case "markdown":
		return "md"
	case "tab":
		return "tsv"
	default:
		return strings.ToLower(strings.TrimSpace(name))
	}
}

func inferSaveFormat(path string) string {
	switch strings.ToLower(filepath.Ext(path)) {
	case ".jsonl", ".ndjson":
		return "jsonl"
	case ".yaml", ".yml":
		return "yaml"
	case ".toml":
		return "toml"
	case ".csv":
		return "csv"
	case ".tsv", ".tab":
		return "tsv"
	case ".md", ".markdown":
		return "md"
	default:
		return ""
	}
}

func decodeRaw(raw, format string) (values.Value, bool, error) {
	decoded, err := formats.Decode(values.DecodeInput{Raw: raw, Format: format})
	return decoded.Value(), decoded.JSONL(), err
}

func encodeValue(value any, format string, pretty bool) ([]byte, error) {
	return formats.Encode(values.EncodeInput{Value: toDocValue(value), Format: format, Pretty: pretty})
}

func cloneDocValue(value any) any {
	switch v := value.(type) {
	case values.Value:
		return v
	case []any:
		out := make([]any, len(v))
		for i, item := range v {
			out[i] = cloneDocValue(item)
		}
		return out
	case map[string]any:
		out := make(map[string]any, len(v))
		for k, item := range v {
			out[k] = cloneDocValue(item)
		}
		return out
	default:
		return v
	}
}

func toDocValue(value any) values.Value {
	switch v := value.(type) {
	case values.Value:
		return v
	case nil:
		return values.Value{}
	case bool:
		return values.NewValue(values.ValueInput{Kind: values.BoolKind, Scalar: values.NewScalar(values.ScalarInput{Bool: v})})
	case string:
		return values.NewValue(values.ValueInput{Kind: values.StringKind, Scalar: values.NewScalar(values.ScalarInput{String: v})})
	case json.Number:
		return values.NewValue(values.ValueInput{Kind: values.NumberKind, Scalar: values.NewScalar(values.ScalarInput{Number: v})})
	case float64:
		return values.NewValue(values.ValueInput{Kind: values.NumberKind, Scalar: values.NewScalar(values.ScalarInput{Number: json.Number(strconv.FormatFloat(v, 'f', -1, 64))})})
	case int:
		return values.NewValue(values.ValueInput{Kind: values.NumberKind, Scalar: values.NewScalar(values.ScalarInput{Number: json.Number(strconv.Itoa(v))})})
	case []any:
		return toArrayValue(v)
	case map[string]any:
		return toMapValue(v)
	default:
		return values.Value{}
	}
}

func toArrayValue(items []any) values.Value {
	out := make([]values.Value, len(items))
	for i, item := range items {
		out[i] = toDocValue(item)
	}
	return values.NewValue(values.ValueInput{Kind: values.ArrayKind, Elements: out})
}

func toMapValue(m map[string]any) values.Value {
	keys := make([]string, 0, len(m))
	for k := range m {
		keys = append(keys, k)
	}
	slices.Sort(keys)
	fields := make([]values.Field, len(keys))
	for i, k := range keys {
		fields[i] = values.Field{Key: k, Value: toDocValue(m[k])}
	}
	return values.NewValue(values.ValueInput{Kind: values.ObjectKind, Fields: fields})
}
