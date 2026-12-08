package main

import (
	"encoding/csv"
	"io"

	"ofam.dev/o-json/subsystems/transforms"
	"ofam.dev/o-json/subsystems/values"
)

// Relation is a flat table. Every row holds every column, in column order.
type Relation struct {
	Columns []string
	Rows    []Object
	source  values.Relation
}

// Value is the relation as a JSON array of row objects.
func (r Relation) Value() []any {
	out := make([]any, len(r.Rows))
	for i, row := range r.Rows {
		out[i] = row
	}
	return out
}

// SourceRelation exposes exact row and cell provenance from the shared plan.
func (r Relation) SourceRelation() values.Relation { return r.source }

func legacyRelation(source values.Relation) Relation {
	columns, rows := source.Columns(), source.Rows()
	out := Relation{Columns: make([]string, columns.ItemCount()), source: source}
	for i := range out.Columns {
		column, _ := columns.At(i)
		out.Columns[i] = column.Name()
	}
	for i := range rows.ItemCount() {
		row, _ := rows.At(i)
		out.Rows = append(out.Rows, legacyRow(row, out.Columns))
	}
	// Legacy flatten keeps a nonnil empty row collection while shallow
	// tables use nil for an empty result. The wrapper preserves both.
	return out
}

func legacyRow(row values.RelationRow, columns []string) Object {
	fields := make(Object, len(columns))
	cells := row.Cells()
	for i, name := range columns {
		cell, _ := cells.At(i)
		value, _ := cell.Value()
		fields[i] = Field{Key: name, Value: operationLegacyValue(value)}
	}
	return fields
}

func TableRelation(v any) Relation { return TableRelationFor(v, values.Revision{}) }

func TableRelationFor(v any, revision values.Revision) Relation {
	source, _ := transforms.Project(values.RelationInput{Root: operationValue(v), Revision: revision, Shallow: true})
	return legacyRelation(source)
}

func Flatten(v any, fields []Path, grain Path, cross, inner bool) (Relation, error) {
	return FlattenFor(v, values.Revision{}, fields, grain, cross, inner)
}

func FlattenFor(v any, revision values.Revision, fields []Path, grain Path, cross, inner bool) (Relation, error) {
	source, err := transforms.Project(values.RelationInput{
		Root: operationValue(v), Revision: revision, Fields: operationPaths(fields),
		Grain: operationPath(grain), Cross: cross, Inner: inner,
	})
	return legacyRelation(source), legacyOperationError(err)
}

// ExportCSV writes r as CSV with a header row. Null is an empty cell and
// objects and arrays are compact JSON.
func ExportCSV(w io.Writer, r Relation) error { return exportDelimited(w, r, ',') }

// ExportTSV writes r as tab-separated values with the CSV quoting rules.
func ExportTSV(w io.Writer, r Relation) error { return exportDelimited(w, r, '\t') }

func exportDelimited(w io.Writer, r Relation, comma rune) error {
	cw := csv.NewWriter(w)
	cw.Comma = comma
	if err := cw.Write(r.Columns); err != nil {
		return err
	}
	rec := make([]string, len(r.Columns))
	for _, row := range r.Rows {
		for i, c := range r.Columns {
			x := cell(row, c)
			if i < len(row) && row[i].Key == c {
				x = row[i].Value
			}
			rec[i] = ""
			if x != nil {
				rec[i] = jqString(x)
			}
		}
		if err := cw.Write(rec); err != nil {
			return err
		}
	}
	cw.Flush()
	return cw.Error()
}
