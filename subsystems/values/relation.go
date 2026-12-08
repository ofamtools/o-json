package values

import "slices"

// RelationData describes an ordered relation with stable row and cell identities.
type RelationData struct {
	Columns []Column
	Rows    []RelationRow
}

type Relation struct {
	columns Columns
	rows    RelationRows
}

func NewRelation(input RelationData) Relation {
	return Relation{
		columns: Columns{items: slices.Clone(input.Columns)},
		rows:    RelationRows{items: slices.Clone(input.Rows)},
	}
}

func (r Relation) Columns() Columns   { return r.columns }
func (r Relation) Rows() RelationRows { return r.rows }
func (r Relation) Empty() bool        { return r.rows.Empty() }

type ColumnInput struct {
	Name string
	Path Path
}

type Column struct {
	data ColumnInput
}

func NewColumn(input ColumnInput) Column { return Column{data: input} }
func (c Column) Name() string            { return c.data.Name }
func (c Column) Path() Path              { return c.data.Path }

type Columns struct {
	items []Column
}

func (c Columns) ItemCount() int { return len(c.items) }
func (c Columns) Empty() bool    { return len(c.items) == 0 }
func (c Columns) At(index int) (Column, bool) {
	return itemAt(c.items, index)
}

type RelationRowInput struct {
	Identity RowIdentity
	Cells    []Cell
}

type RelationRow struct {
	identity RowIdentity
	cells    Cells
}

func NewRelationRow(input RelationRowInput) RelationRow {
	return RelationRow{identity: input.Identity, cells: Cells{items: slices.Clone(input.Cells)}}
}

func (r RelationRow) Identity() RowIdentity { return r.identity }
func (r RelationRow) Cells() Cells          { return r.cells }

type RelationRows struct {
	items []RelationRow
}

func (r RelationRows) ItemCount() int { return len(r.items) }
func (r RelationRows) Empty() bool    { return len(r.items) == 0 }
func (r RelationRows) At(index int) (RelationRow, bool) {
	return itemAt(r.items, index)
}

// CellInput distinguishes explicit JSON null from padding for an absent value.
type CellInput struct {
	Value    Value
	Present  bool
	Identity RowIdentity
}

type Cell struct {
	data CellInput
}

func NewCell(input CellInput) Cell   { return Cell{data: input} }
func (c Cell) Value() (Value, bool)  { return c.data.Value, c.data.Present }
func (c Cell) Identity() RowIdentity { return c.data.Identity }

type Cells struct {
	items []Cell
}

func (c Cells) ItemCount() int { return len(c.items) }
func (c Cells) Empty() bool    { return len(c.items) == 0 }
func (c Cells) At(index int) (Cell, bool) {
	return itemAt(c.items, index)
}
