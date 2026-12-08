package formats

import "ofam.dev/o-json/subsystems/values"

type ExportPlan struct{ input values.EncodeInput }

func NewExportPlan(input values.EncodeInput) ExportPlan { return ExportPlan{input: input} }

func (p ExportPlan) Encode() ([]byte, error) {
	var table *Table
	if p.input.Relation != nil {
		converted := relationTable(*p.input.Relation)
		table = &converted
	}
	return (engine{}).encodeRaw(encoding{value: NativeValue(p.input.Value), table: table, pretty: p.input.Pretty}, p.input.Format)
}

func relationTable(relation values.Relation) Table {
	columnEntries := relation.Columns()
	columns := make([]string, columnEntries.ItemCount())
	for i := range columns {
		column, _ := columnEntries.At(i)
		columns[i] = column.Name()
	}
	rowEntries := relation.Rows()
	rows := make([]Object, rowEntries.ItemCount())
	for i := range rows {
		row, _ := rowEntries.At(i)
		rows[i] = relationRow(columns, row.Cells())
	}
	return NewTable(columns, rows)
}

func relationRow(columns []string, cells values.Cells) Object {
	row := make(Object, len(columns))
	for i, column := range columns {
		cell, _ := cells.At(i)
		value, present := cell.Value()
		var native any
		if present {
			native = NativeValue(value)
		}
		row[i] = NewField(column, native)
	}
	return row
}
