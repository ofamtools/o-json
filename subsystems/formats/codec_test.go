package formats

import (
	"errors"
	"testing"

	"ofam.dev/o-json/subsystems/values"
)

func TestJSONCDiagnosticPosition(t *testing.T) {
	_, err := Decode(values.DecodeInput{Raw: "[1,\n/* tail\n", Format: "jsonc"})
	var parse *ParseError
	if !errors.As(err, &parse) {
		t.Fatalf("expected syntax diagnostic, got %v", err)
	}
	if parse.Offset() != 4 || parse.Line() != 2 || parse.Column() != 1 {
		t.Fatalf("unexpected position %d:%d (byte %d)", parse.Line(), parse.Column(), parse.Offset())
	}
}

func TestJSONLOrderedCodec(t *testing.T) {
	const text = "{\"z\":0,\"a\":null,\"z\":9007199254740993}\n\n{\"x\":1}\n"
	decoded, err := Decode(values.DecodeInput{Raw: text})
	if err != nil || !decoded.JSONL() {
		t.Fatalf("expected JSONL, got %v", err)
	}
	got, err := Encode(values.EncodeInput{Value: decoded.Value(), Format: "jsonl"})
	if want := "{\"z\":9007199254740993,\"a\":null}\n{\"x\":1}\n"; err != nil || string(got) != want {
		t.Fatalf("encode = %q, %v, want %q", got, err, want)
	}
}

func TestRelationExportAllColumns(t *testing.T) {
	columns := []values.Column{
		values.NewColumn(values.ColumnInput{Name: "first"}),
		values.NewColumn(values.ColumnInput{Name: "hidden"}),
		values.NewColumn(values.ColumnInput{Name: "last"}),
	}
	cells := []values.Cell{
		values.NewCell(values.CellInput{Value: ValueOf("shown"), Present: true}),
		values.NewCell(values.CellInput{Value: ValueOf("comma,value"), Present: true}),
		values.NewCell(values.CellInput{Value: ValueOf("outside viewport"), Present: true}),
	}
	relation := values.NewRelation(values.RelationData{
		Columns: columns,
		Rows:    []values.RelationRow{values.NewRelationRow(values.RelationRowInput{Cells: cells})},
	})
	got, err := Encode(values.EncodeInput{Relation: &relation, Format: "csv"})
	if want := "first,hidden,last\nshown,\"comma,value\",outside viewport\n"; err != nil || string(got) != want {
		t.Fatalf("export = %q, %v, want %q", got, err, want)
	}
}
