package formats

import (
	"bytes"
	"fmt"
	"strings"
)

type encoding struct {
	value  any
	table  *Table
	pretty bool
}

func (e encoding) Value() any   { return e.value }
func (e encoding) Pretty() bool { return e.pretty }

type Table struct {
	columns []string
	rows    []Object
}

func NewTable(columns []string, rows []Object) Table {
	copyRows := make([]Object, len(rows))
	for i, row := range rows {
		copyRows[i] = append(Object(nil), row...)
	}
	return Table{columns: append([]string(nil), columns...), rows: copyRows}
}

func (t Table) Columns() []string { return append([]string(nil), t.columns...) }
func (t Table) Empty() bool       { return len(t.columns) == 0 }

func (t Table) writeRows(write func([]string) error) error {
	cells := make([]string, len(t.columns))
	for _, row := range t.rows {
		for i, column := range t.columns {
			cells[i] = cellText(row, i, column)
		}
		if err := write(cells); err != nil {
			return err
		}
	}
	return nil
}

func cellText(row Object, i int, column string) string {
	value, _ := row.Get(column)
	if i < len(row) && row[i].Key() == column {
		value = row[i].Value()
	}
	switch v := value.(type) {
	case nil:
		return ""
	case string:
		return v
	default:
		data, _ := FormatJSON(v, false)
		return string(data)
	}
}

// EncodeRaw keeps native codec values for existing callers during migration.
func EncodeRaw(value any, table *Table, format string, pretty bool) ([]byte, error) {
	return (engine{}).encodeRaw(encoding{value: value, table: table, pretty: pretty}, format)
}

func (engine) encodeRaw(input encoding, format string) ([]byte, error) {
	codec, ok := codecs[NormalizeFormat(format)]
	if ok && codec.CanEncode() {
		return codec.Encode(input)
	}
	return nil, fmt.Errorf("unknown output format %q (use json, jsonl, jsonc, yaml, toml, csv, tsv, md)", format)
}

func encodeJSON(input encoding) ([]byte, error) {
	return terminatedJSON(input.Value(), input.Pretty())
}
func encodePretty(input encoding) ([]byte, error)   { return terminatedJSON(input.Value(), true) }
func encodeMinified(input encoding) ([]byte, error) { return terminatedJSON(input.Value(), false) }
func encodeYAML(input encoding) ([]byte, error)     { return EncodeYAML(input.Value()) }
func encodeTOML(input encoding) ([]byte, error)     { return EncodeTOML(input.Value()) }

func terminatedJSON(value any, pretty bool) ([]byte, error) {
	data, err := FormatJSON(value, pretty)
	if err != nil {
		return nil, err
	}
	return append(data, '\n'), nil
}

func encodeJSONL(input encoding) ([]byte, error) {
	items, ok := input.Value().([]any)
	if !ok {
		items = []any{input.Value()}
	}
	var buf bytes.Buffer
	for _, item := range items {
		data, err := terminatedJSON(item, false)
		if err != nil {
			return nil, err
		}
		buf.Write(data)
	}
	return buf.Bytes(), nil
}

func (input encoding) encodeTable(format string, write func(*bytes.Buffer, Table) error) ([]byte, error) {
	if input.table == nil || input.table.Empty() {
		return nil, fmt.Errorf("%s needs rows: flatten (F) or pick a table first", format)
	}
	var buf bytes.Buffer
	err := write(&buf, *input.table)
	return buf.Bytes(), err
}

func encodeCSV(input encoding) ([]byte, error) {
	return input.encodeTable("csv", func(w *bytes.Buffer, table Table) error {
		return ExportDelimited(w, table, ',')
	})
}

func encodeTSV(input encoding) ([]byte, error) {
	return input.encodeTable("tsv", func(w *bytes.Buffer, table Table) error {
		return ExportDelimited(w, table, '\t')
	})
}

func encodeMarkdown(input encoding) ([]byte, error) {
	return input.encodeTable("md", func(w *bytes.Buffer, table Table) error {
		return ExportMarkdownTable(w, table)
	})
}

// SaveFormats lists output formats in picker order.
func SaveFormats() []string {
	return []string{"pretty", "minified", "jsonl", "csv", "tsv", "yaml", "toml", "md"}
}

func UnknownSaveFormat(format string) error {
	return fmt.Errorf("unknown format %q (use %s)", format, strings.Join(SaveFormats(), ", "))
}
