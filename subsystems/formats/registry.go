package formats

import (
	"path/filepath"
	"strings"
)

type codecSpec struct {
	decode func(string) (any, error)
	encode func(encoding) ([]byte, error)
}

func (c codecSpec) CanDecode() bool                       { return c.decode != nil }
func (c codecSpec) CanEncode() bool                       { return c.encode != nil }
func (c codecSpec) Decode(raw string) (any, error)        { return c.decode(raw) }
func (c codecSpec) Encode(input encoding) ([]byte, error) { return c.encode(input) }

var codecs = map[string]codecSpec{
	"json":     {ParseJSON, encodeJSON},
	"jsonl":    {decodeJSONL, encodeJSONL},
	"jsonc":    {decodeJSONC, encodeJSON},
	"yaml":     {ParseYAML, encodeYAML},
	"toml":     {ParseTOML, encodeTOML},
	"csv":      {decodeCSV, encodeCSV},
	"tsv":      {decodeTSV, encodeTSV},
	"md":       {nil, encodeMarkdown},
	"pretty":   {nil, encodePretty},
	"minified": {nil, encodeMinified},
}

var aliases = map[string]string{
	"yml": "yaml", "ndjson": "jsonl", "markdown": "md", "tab": "tsv",
}

var inputExtensions = map[string]string{
	".jsonl": "jsonl", ".ndjson": "jsonl", ".jsonc": "jsonc",
	".yaml": "yaml", ".yml": "yaml", ".toml": "toml",
	".csv": "csv", ".tsv": "tsv", ".tab": "tsv",
}

// InputFormats lists the formats accepted by input surfaces in their display order.
func InputFormats() []string {
	return []string{"json", "jsonl", "jsonc", "yaml", "toml", "csv", "tsv", "embedded"}
}

// OutputFormats lists the formats accepted by output surfaces in their display order.
func OutputFormats() []string {
	return []string{"json", "jsonl", "jsonc", "yaml", "toml", "csv", "tsv", "md", "pretty", "minified"}
}

// NormalizeFormat resolves a user-spelled codec name.
func NormalizeFormat(name string) string {
	name = strings.ToLower(strings.TrimSpace(name))
	if normalized, ok := aliases[name]; ok {
		return normalized
	}
	return name
}

// InferInputFormat returns the explicit format indicated by a filename.
func InferInputFormat(path string) string {
	return inputExtensions[strings.ToLower(filepath.Ext(path))]
}

// InferSaveFormat returns the explicit save projection indicated by a filename.
func InferSaveFormat(path string) string {
	extension := strings.ToLower(filepath.Ext(path))
	switch extension {
	case ".jsonc":
		return ""
	case ".md", ".markdown":
		return "md"
	default:
		return inputExtensions[extension]
	}
}

func decodeJSONL(raw string) (any, error) { return parseJSONLStrict(raw) }
func decodeJSONC(raw string) (any, error) { return ParseJSON(normalizeJSONC(raw)) }
func decodeCSV(raw string) (any, error)   { return ParseDelimited(raw, ',') }
func decodeTSV(raw string) (any, error)   { return ParseDelimited(raw, '\t') }

// DecodeRaw runs one codec, keeping the native ordered tree for extraction.
func DecodeRaw(raw, format string) (any, bool, error) {
	return (engine{}).decodeRaw(raw, format)
}
