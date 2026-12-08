package transforms

import (
	"slices"
	"strings"

	"ofam.dev/o-json/subsystems/values"
)

func tableKeys(items []Value, excluded ...string) []string {
	seen := map[string]bool{}
	for _, key := range excluded {
		seen[key] = true
	}
	var columns []string
	for _, item := range items {
		fields, _ := object(item)
		for _, field := range fields {
			if !seen[field.Key] {
				seen[field.Key] = true
				columns = append(columns, field.Key)
			}
		}
	}
	return columns
}

func (e evaluator) pivot(v Value, fields []string, pivotCol, valCol string) (Value, error) {
	items, err := needArray(v, "pivot")
	if err != nil {
		return Value{}, err
	}
	if len(fields) == 0 {
		fields = tableKeys(items, pivotCol, valCol)
	}
	plan := pivotPlan{groups: make(map[string]*pivotRow)}
	for _, item := range items {
		if item.Kind() == values.ObjectKind {
			e.pivotItem(&plan, item, fields, pivotCol, valCol)
		}
	}
	return plan.value(), nil
}

type pivotPlan struct {
	columns []string
	order   []string
	groups  map[string]*pivotRow
}

type pivotRow struct {
	base   Object
	values map[string]Value
}

func (r *pivotRow) put(column string, value Value) { r.values[column] = value }

func (r *pivotRow) value(columns []string) Value {
	row := r.base
	for _, column := range columns {
		row = row.set(column, r.values[column])
	}
	return row.value()
}

func (p *pivotPlan) row(key string, base Object) *pivotRow {
	row := p.groups[key]
	if row == nil {
		row = &pivotRow{base: base, values: make(map[string]Value)}
		p.groups[key] = row
		p.order = append(p.order, key)
	}
	return row
}

func (p *pivotPlan) addColumn(column string) {
	if !slices.Contains(p.columns, column) {
		p.columns = append(p.columns, column)
	}
}

func (p *pivotPlan) value() Value {
	out := make([]Value, 0, len(p.order))
	for _, key := range p.order {
		out = append(out, p.groups[key].value(p.columns))
	}
	return arrayValue(out)
}

func (e evaluator) pivotItem(p *pivotPlan, item Value, fields []string, pivotCol, valCol string) {
	parts := make([]string, len(fields))
	base := make(Object, len(fields))
	for i, column := range fields {
		value := cell(item, column)
		parts[i] = e.canonicalKey(value)
		base[i] = Field{Key: column, Value: value}
	}
	row := p.row(strings.Join(parts, "\x00"), base)
	raw := cell(item, pivotCol)
	if raw.Kind() != values.NullKind {
		column := e.stringify(raw)
		p.addColumn(column)
		row.put(column, cell(item, valCol))
	}
}

func unpivot(v Value, names []string, keyCol, valCol string) (Value, error) {
	items, err := needArray(v, "unpivot")
	if err != nil {
		return Value{}, err
	}
	if len(names) == 0 {
		names = tableKeys(items)
		if len(names) > 1 {
			names = names[1:]
		}
	}
	var out []Value
	for _, item := range items {
		fields, _ := object(item)
		out = append(out, unpivotFields(fields, names, keyCol, valCol)...)
	}
	return arrayValue(out), nil
}

func unpivotFields(fields Object, names []string, keyCol, valCol string) []Value {
	var keep Object
	for _, f := range fields {
		if !slices.Contains(names, f.Key) {
			keep = append(keep, f)
		}
	}
	var out []Value
	for _, column := range names {
		if value, exists := fields.get(column); exists {
			out = append(out, keep.set(keyCol, stringValue(column)).set(valCol, value).value())
		}
	}
	return out
}
