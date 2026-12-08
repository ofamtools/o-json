package transforms

import "ofam.dev/o-json/subsystems/values"

// tableItem describes the row's data and the concrete document location it came from.
type tableItem struct {
	row       Value
	path      Path
	key       string
	keyColumn string
	synthetic bool
}

func (item tableItem) keyColumnName() string { return item.keyColumn }
func (item tableItem) value() Value          { return item.row }
func (item tableItem) sourcePath() Path      { return item.path }

func tableItems(root Value) []tableItem {
	if items, ok := array(root); ok {
		out := make([]tableItem, len(items))
		for i, item := range items {
			out[i] = tableItem{row: item, path: (Path{}).Child(indexSegment(i))}
		}
		return out
	}
	if fields, ok := object(root); ok {
		return objectTableItems(fields)
	}
	return []tableItem{{row: root}}
}

func objectTableItems(fields Object) []tableItem {
	allObjects := len(fields) > 0
	for _, field := range fields {
		allObjects = allObjects && field.Value.Kind() == values.ObjectKind
	}
	keyColumn := "key"
	if allObjects {
		for _, field := range fields {
			if _, found := field.Value.At(keySegment(keyColumn)); found {
				keyColumn = "$key"
			}
		}
	}
	var out []tableItem
	for _, field := range fields {
		row := field.Value
		if !allObjects {
			row = Object{{Key: "value", Value: row}}.value()
		}
		out = append(out, tableItem{
			row: row, path: (Path{}).Child(keySegment(field.Key)), key: field.Key,
			keyColumn: keyColumn, synthetic: !allObjects,
		})
	}
	return out
}

func tableColumns(items []tableItem) (names []string, scalar string) {
	seen := map[string]bool{}
	add := func(name string) {
		if !seen[name] {
			seen[name] = true
			names = append(names, name)
		}
	}
	for _, item := range items {
		if item.keyColumnName() != "" {
			add(item.keyColumnName())
		}
		fields, _ := object(item.value())
		for _, field := range fields {
			add(field.Key)
		}
	}
	for _, item := range items {
		if item.value().Kind() != values.ObjectKind {
			scalar = "value"
			if seen[scalar] {
				scalar = "$value"
			}
			add(scalar)
			break
		}
	}
	return names, scalar
}

func shallowRelation(root Value, revision values.Revision) values.Relation {
	items := tableItems(root)
	names, scalar := tableColumns(items)
	data := values.RelationData{Columns: make([]values.Column, len(names))}
	for i, name := range names {
		data.Columns[i] = values.NewColumn(values.ColumnInput{Name: name})
	}
	for _, item := range items {
		row := selectedRow{}.withSource(item.sourcePath())
		for _, name := range names {
			row = row.withCell(item.cell(name, scalar))
		}
		data.Rows = append(data.Rows, row.result(revision))
	}
	return values.NewRelation(data)
}

func (item tableItem) cell(column, scalar string) selectedCell {
	key := keySegment(column)
	path := item.path.Child(key)
	switch {
	case item.keyColumn != "" && item.keyColumn == column:
		return selectedCell{column, stringValue(item.key), item.path, true}
	case item.synthetic && column == "value":
		path = item.path
	case item.row.Kind() != values.ObjectKind && scalar == column:
		return selectedCell{column, item.row, item.path, true}
	}
	value, present := item.row.At(key)
	return selectedCell{column, value, path, present}
}
