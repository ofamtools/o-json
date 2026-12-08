package transforms

import (
	"fmt"
	"regexp"
	"slices"
	"sort"
	"strings"

	"ofam.dev/o-json/subsystems/values"
)

func renameOrDrop(v Value, op Step) (Value, error) {
	return eachRow(v, func(o Object) (Object, error) {
		i := o.index(op.Field)
		switch {
		case i < 0:
			return o, nil
		case op.Kind == "drop":
			return append(o[:i], o[i+1:]...), nil
		case o.index(op.Name) >= 0:
			return nil, fmt.Errorf("rename: column %q already exists", op.Name)
		default:
			o[i].Key = op.Name
			return o, nil
		}
	})
}

func sortOrder(items []Value, column string, desc bool) []int {
	key := func(value Value) Value {
		if column == "" {
			return value
		}
		return cell(value, column)
	}
	order := make([]int, len(items))
	for i := range order {
		order[i] = i
	}
	sort.SliceStable(order, func(i, j int) bool {
		return jqCompare(key(items[order[i]]), key(items[order[j]])) < 0
	})
	if desc {
		slices.Reverse(order)
	}
	return order
}

func sortedRows(items []Value, column string, desc bool) []Value {
	order := sortOrder(items, column, desc)
	out := make([]Value, len(items))
	for i, source := range order {
		out[i] = items[source]
	}
	return out
}

func (e evaluator) group(v Value, op Step) (Value, error) {
	items, err := needArray(v, "group")
	if err != nil {
		return Value{}, err
	}
	sorted := sortedRows(items, op.Field, false)
	var groups [][]Value
	for i, item := range sorted {
		if i == 0 || jqCompare(cell(item, op.Field), cell(sorted[i-1], op.Field)) != 0 {
			groups = append(groups, nil)
		}
		groups[len(groups)-1] = append(groups[len(groups)-1], item)
	}
	if op.Mode == "object" {
		return e.groupObject(groups, op.Field)
	}
	out := make([]Value, len(groups))
	for i, group := range groups {
		out[i] = Object{{Key: op.Field, Value: cell(group[0], op.Field)}, {Key: op.Name, Value: arrayValue(group)}}.value()
	}
	return arrayValue(out), nil
}

func (e evaluator) groupObject(groups [][]Value, field string) (Value, error) {
	out := Object{}
	for _, group := range groups {
		key := e.stringify(cell(group[0], field))
		if out.index(key) >= 0 {
			return Value{}, fmt.Errorf("group: two groups share the key %q", key)
		}
		out = append(out, Field{Key: key, Value: arrayValue(group)})
	}
	return out.value(), nil
}

// ASCIILower matches jq's ascii_downcase.
func ASCIILower(s string) string {
	b := []byte(s)
	for i, c := range b {
		if c >= 'A' && c <= 'Z' {
			b[i] = c + 32
		}
	}
	return string(b)
}

func anyScalar(v Value, test func(Value) bool) bool {
	switch v.Kind() {
	case values.NullKind:
		return false
	case values.ObjectKind, values.ArrayKind:
		children := v.Children()
		for i := range children.ItemCount() {
			child, _ := children.At(i)
			if anyScalar(child.Value(), test) {
				return true
			}
		}
		return false
	default:
		return test(v)
	}
}

func fuzzyMatch(s, q string) bool {
	query := []rune(q)
	i := 0
	for _, r := range s {
		if i < len(query) && query[i] == r {
			i++
		}
	}
	return i == len(query)
}

func (e evaluator) predicate(op Step) func(Value) bool {
	q := op.Query
	qn, isNumber := JSONNumber(q)
	re, _ := regexp.Compile(q)
	equal := func(v Value) bool {
		return e.stringify(v) == q || isNumber && v.Kind() == values.NumberKind && numeric(v) == qn
	}
	scalar := e.scalarPredicate(op, qn, re, equal)
	return func(v Value) bool {
		if op.Field != "" {
			v = cell(v, op.Field)
			if op.Mode == "eq" || op.Mode == "ne" {
				return equal(v) != (op.Mode == "ne")
			}
		}
		return anyScalar(v, scalar) != (op.Mode == "ne")
	}
}

func (e evaluator) scalarPredicate(op Step, qn float64, re *regexp.Regexp, equal func(Value) bool) func(Value) bool {
	q := op.Query
	switch op.Mode {
	case "substring":
		return func(v Value) bool { return strings.Contains(ASCIILower(e.stringify(v)), ASCIILower(q)) }
	case "fuzzy":
		return func(v Value) bool { return fuzzyMatch(ASCIILower(e.stringify(v)), ASCIILower(q)) }
	case "regex":
		return func(v Value) bool { return re.MatchString(e.stringify(v)) }
	case "contains":
		return func(v Value) bool { return strings.Contains(e.stringify(v), q) }
	case "eq", "ne":
		return equal
	case "gt":
		return func(v Value) bool { return v.Kind() == values.NumberKind && numeric(v) > qn }
	default:
		return func(v Value) bool { return v.Kind() == values.NumberKind && numeric(v) < qn }
	}
}

func (e evaluator) filterRows(v Value, op Step) (Value, error) {
	items, err := needArray(v, "filter")
	if err != nil {
		return Value{}, err
	}
	out := make([]Value, 0, len(items))
	keep := e.predicate(op)
	for _, item := range items {
		if keep(item) {
			out = append(out, item)
		}
	}
	return arrayValue(out), nil
}

func numeric(v Value) float64 {
	scalar, _ := v.Scalar()
	n, _ := scalar.Number().Float64()
	return n
}

func rank(v Value) int {
	switch v.Kind() {
	case values.NullKind:
		return 0
	case values.BoolKind:
		scalar, _ := v.Scalar()
		if scalar.Bool() {
			return 2
		}
		return 1
	case values.NumberKind:
		return 3
	case values.StringKind:
		return 4
	case values.ArrayKind:
		return 5
	default:
		return 6
	}
}

func jqCompare(a, b Value) int {
	if difference := rank(a) - rank(b); difference != 0 {
		return difference
	}
	switch a.Kind() {
	case values.NumberKind:
		return compareNumbers(a, b)
	case values.StringKind:
		x, _ := a.Scalar()
		y, _ := b.Scalar()
		return strings.Compare(x.String(), y.String())
	case values.ArrayKind:
		return compareArrays(a, b)
	case values.ObjectKind:
		return compareObjects(a, b)
	default:
		return 0
	}
}

func compareNumbers(a, b Value) int {
	x, y := numeric(a), numeric(b)
	if x < y {
		return -1
	}
	if x > y {
		return 1
	}
	return 0
}

func compareArrays(a, b Value) int {
	x, y := a.Children(), b.Children()
	for i := 0; i < min(x.ItemCount(), y.ItemCount()); i++ {
		left, _ := x.At(i)
		right, _ := y.At(i)
		if n := jqCompare(left.Value(), right.Value()); n != 0 {
			return n
		}
	}
	return x.ItemCount() - y.ItemCount()
}

func compareObjects(a, b Value) int {
	x, y := sortedKeys(a), sortedKeys(b)
	if n := slices.Compare(x, y); n != 0 {
		return n
	}
	for _, key := range x {
		if n := jqCompare(cell(a, key), cell(b, key)); n != 0 {
			return n
		}
	}
	return 0
}

func sortedKeys(v Value) []string {
	fields, _ := object(v)
	keys := make([]string, len(fields))
	for i, f := range fields {
		keys[i] = f.Key
	}
	slices.Sort(keys)
	return keys
}
