package main

import (
	"bytes"
	"errors"
	"flag"
	"fmt"
	"io"

	"ofam.dev/o-json/subsystems/formats"
)

var InputFormats = formats.InputFormats()
var OutputFormats = formats.OutputFormats()

func NormalizeFormat(name string) string  { return formats.NormalizeFormat(name) }
func InferInputFormat(path string) string { return formats.InferInputFormat(path) }

func ParseFormat(raw, format string) (any, bool, error) {
	parsed, err := ParseInput(raw, format, ScanOptions{})
	return parsed.Value, parsed.JSONL, err
}

func StripJSONC(raw string) string { return formats.StripJSONC(raw) }

func ParseDelimited(raw string, comma rune) ([]any, error) {
	values, err := formats.ParseDelimited(raw, comma)
	for i, value := range values {
		values[i] = fromFormatValue(value)
	}
	return values, err
}

func EncodeFormat(value any, format string, pretty bool) ([]byte, error) {
	return formats.EncodeRaw(toFormatValue(value), tableForCodec(value, format), format, pretty)
}

func ExportMarkdownTable(w io.Writer, relation Relation) error {
	return formats.ExportMarkdownTable(w, formatTable(relation))
}

func tableForCodec(value any, format string) *formats.Table {
	switch NormalizeFormat(format) {
	case "csv", "tsv", "md":
		table := formatTable(TableRelation(value))
		return &table
	default:
		return nil
	}
}

func formatTable(relation Relation) formats.Table {
	rows := make([]formats.Object, len(relation.Rows))
	for i, row := range relation.Rows {
		rows[i] = toFormatValue(row).(formats.Object)
	}
	return formats.NewTable(relation.Columns, rows)
}

func toFormatValue(value any) any {
	switch value := value.(type) {
	case Object:
		out := make(formats.Object, len(value))
		for i, field := range value {
			out[i] = formats.NewField(field.Key, toFormatValue(field.Value))
		}
		return out
	case []any:
		out := make([]any, len(value))
		for i, item := range value {
			out[i] = toFormatValue(item)
		}
		return out
	default:
		return value
	}
}

func fromFormatValue(value any) any {
	switch value := value.(type) {
	case formats.Object:
		out := make(Object, len(value))
		for i, field := range value {
			out[i] = Field{Key: field.Key(), Value: fromFormatValue(field.Value())}
		}
		return out
	case []any:
		out := make([]any, len(value))
		for i, item := range value {
			out[i] = fromFormatValue(item)
		}
		return out
	default:
		return value
	}
}

// convertCmd implements `o-json convert FILE|- --from FMT --to FMT [--compact|--pretty] [--timeline]`.
func convertCmd(args []string, stdin io.Reader, stdout, stderr io.Writer) int {
	usage := "usage: " + subUsage["convert"]
	fs := flag.NewFlagSet("o-json convert", flag.ContinueOnError)
	fs.SetOutput(stderr)
	fs.Usage = func() { fmt.Fprintln(stderr, usage); fs.PrintDefaults() }
	from := fs.String("from", "", "input format: json, jsonl, jsonc, yaml, toml, csv, tsv (default: auto)")
	to := fs.String("to", "json", "output format: json, jsonl, jsonc, yaml, toml, csv, tsv, md")
	compact := fs.Bool("compact", false, "compact JSON output")
	pretty := fs.Bool("pretty", true, "pretty-print JSON output")
	timeline := fs.Bool("timeline", false, "render Markdown output as a timeline when --to md")
	pos, err := parseArgs(fs, args)
	if err != nil {
		if errors.Is(err, flag.ErrHelp) {
			return 0
		}
		return 2
	}
	if len(pos) != 1 {
		fmt.Fprintf(stderr, "o-json convert: expected 1 argument, got %d\n%s\n", len(pos), usage)
		return 2
	}
	fail := func(code int, err error) int {
		fmt.Fprintf(stderr, "o-json convert: %v\n", err)
		return code
	}
	raw, err := readSource(pos[0], stdin)
	if err != nil {
		return fail(1, err)
	}
	inFmt := *from
	if inFmt == "" && pos[0] != "-" {
		inFmt = InferInputFormat(pos[0])
	}
	v, _, err := ParseFormat(raw, inFmt)
	if err != nil {
		return fail(1, fmt.Errorf("%s: %w", pos[0], err))
	}
	outFmt := NormalizeFormat(*to)
	if outFmt == "md" && *timeline {
		entries := TimelineFromValue(v)
		var buf bytes.Buffer
		if err := ExportMarkdownTimeline(&buf, entries, nil); err != nil {
			return fail(2, err)
		}
		if _, err := stdout.Write(buf.Bytes()); err != nil {
			return fail(1, err)
		}
		return 0
	}
	data, err := EncodeFormat(v, outFmt, *pretty && !*compact)
	if err != nil {
		return fail(2, err)
	}
	if _, err := stdout.Write(data); err != nil {
		return fail(1, err)
	}
	return 0
}

// parseOther and parseJSONLStrict keep the former scanner callable while
// the documents peer replaces its dispatch.
func parseOther(raw, _, format string) (any, error) {
	value, _, err := formats.DecodeRaw(raw, format)
	return fromFormatValue(value), legacyFormatError(err)
}

func parseJSONLStrict(raw string) ([]any, error) {
	value, _, err := formats.DecodeRaw(raw, "jsonl")
	rows, _ := fromFormatValue(value).([]any)
	return rows, legacyFormatError(err)
}
