package transforms

import "ofam.dev/o-json/subsystems/values"

func flatten(root Value, revision values.Revision, step Step) (values.Relation, error) {
	selection, err := FlattenSelection(step)
	if err != nil {
		return values.Relation{}, err
	}
	data := values.RelationData{Columns: []values.Column{}}
	selection.Terms(Path{}, func(term *Selection, path Path) {
		data.Columns = append(data.Columns, values.NewColumn(values.ColumnInput{Name: term.Column(), Path: path}))
	})
	for _, row := range selection.rows(root, true, Path{}, false, step.Inner) {
		data.Rows = append(data.Rows, row.result(revision))
	}
	return values.NewRelation(data), nil
}

type selectedCell struct {
	name    string
	value   Value
	path    Path
	present bool
}

type selectedRow struct {
	cells   []selectedCell
	sources []Path
}

func (r selectedRow) withCell(cell selectedCell) selectedRow {
	r.cells = append(r.cells, cell)
	return r
}

func (r selectedRow) withSource(path Path) selectedRow {
	if len(r.sources) == 0 {
		r.sources = []Path{path}
	}
	return r
}

func (r selectedRow) joined(other selectedRow) selectedRow {
	return selectedRow{
		cells:   appended(r.cells, other.cells),
		sources: appended(r.sources, other.sources),
	}
}

func appended[T any](a, b []T) []T {
	out := make([]T, 0, len(a)+len(b))
	return append(append(out, a...), b...)
}

func location(revision values.Revision, path Path) values.Location {
	return values.NewLocation(revision.Ref(), revision, path)
}

func identity(revision values.Revision, paths ...Path) values.RowIdentity {
	sources := make([]values.Location, len(paths))
	for i, path := range paths {
		sources[i] = location(revision, path)
	}
	return values.NewRowIdentity(values.RowInput{Locations: sources})
}

func (c selectedCell) result(revision values.Revision) values.Cell {
	input := values.CellInput{Value: c.value, Present: c.present}
	if c.present {
		input.Identity = identity(revision, c.path)
	}
	return values.NewCell(input)
}

func (r selectedRow) result(revision values.Revision) values.RelationRow {
	cells := make([]values.Cell, len(r.cells))
	for i, cell := range r.cells {
		cells[i] = cell.result(revision)
	}
	if len(r.sources) == 0 {
		r = r.withSource(Path{})
	}
	return values.NewRelationRow(values.RelationRowInput{Identity: identity(revision, r.sources...), Cells: cells})
}

func (s *Selection) rows(root Value, present bool, path Path, nested, inner bool) []selectedRow {
	out := []selectedRow{{}}
	if s.terminal {
		out = []selectedRow{{cells: []selectedCell{{s.column, root, path, present}}}}
	}
	for _, child := range s.children {
		right := child.rowPart(root, present, path, nested, inner)
		next := make([]selectedRow, 0, len(out)*len(right))
		for _, a := range out {
			for _, b := range right {
				next = append(next, a.joined(b))
			}
		}
		out = next
	}
	return out
}

func (s *Selection) rowPart(root Value, present bool, path Path, nested, inner bool) []selectedRow {
	if !s.part.IsWildcard() {
		branch, found := root.At(s.part)
		return s.rows(branch, present && found, path.Child(s.part), true, inner)
	}
	var out []selectedRow
	items, _ := array(root)
	for index, item := range items {
		itemPath := path.Child(indexSegment(index))
		for _, row := range s.rows(item, true, itemPath, true, inner) {
			out = append(out, row.withSource(itemPath))
		}
	}
	if len(out) == 0 && nested && !inner {
		row := selectedRow{}
		s.Terms(Path{}, func(term *Selection, _ Path) {
			row = row.withCell(selectedCell{name: term.Column()})
		})
		out = append(out, row)
	}
	return out
}

// RelationValue produces the ordered array of row objects a flatten step emits.
func RelationValue(relation values.Relation) Value {
	rows, columns := relation.Rows(), relation.Columns()
	out := make([]Value, rows.ItemCount())
	for i := range out {
		row, _ := rows.At(i)
		cells := row.Cells()
		fields := make(Object, columns.ItemCount())
		for j := range fields {
			col, _ := columns.At(j)
			cell, _ := cells.At(j)
			v, _ := cell.Value()
			fields[j] = Field{Key: col.Name(), Value: v}
		}
		out[i] = fields.value()
	}
	return arrayValue(out)
}
