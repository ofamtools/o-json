package queries

import (
	"errors"
	"fmt"
	"strings"

	"ofam.dev/o-json/subsystems/formats"
	"ofam.dev/o-json/subsystems/values"
)

type path = values.Path
type step = values.Step

// JQPlan binds a recipe to portable jq code generation.
type JQPlan struct {
	recipe values.Recipe
}

func NewJQPlan(input values.RecipeInput) JQPlan {
	return JQPlan{recipe: values.NewRecipe(input)}
}

func (p JQPlan) Generate() (string, error) {
	program, unsupported := synthesize(p.recipe.Steps())
	return program, errors.Join(p.recipe.Validate(), unsupported)
}

type jqDefinition struct {
	name, def string
}

func (d jqDefinition) render(used map[string]bool) string {
	if used[d.name] {
		return d.def
	}
	return ""
}

// jqDefs are the helpers a synthesized program may use, in output order.
// Each mirrors one rule of the Go engine so both agree on every input.
var jqDefs = []jqDefinition{
	{"get", `def get(f): first(f?, null);`},
	{"col", `def col($k): first(.[$k]?, null);`},
	{"each", `def each: if type == "array" then .[] else empty end;`},
	{"left", `def left(f; $pad): [f] | if length == 0 then $pad else .[] end;`},
	{"obj", `def obj(f): if type == "object" then f else null end;`},
	{"arr", `def arr(f): if type == "array" then f else null end;`},
	{"need", `def need($t; $op): if type == $t then . else error($op + " needs an " + $t + ", got " + type) end;`},
	{"rows", `def rows(f): if type == "array" then map(if type == "object" then f else . end) elif type == "object" then f else . end;`},
	{"cells", `def cells: .. | select(type == "string" or type == "number" or type == "boolean");`},
	{"fuzzy", `def fuzzy($q): ($q | explode) as $c | (reduce explode[] as $x (0; if . < ($c | length) and $c[.] == $x then . + 1 else . end)) == ($c | length);`},
	{"keyby", `def keyby(f): need("array"; "array-object") | reduce .[] as $e ({}; ($e | get(f)) as $k | if ($k | type | IN("string", "number", "boolean") | not) then error("array-object: an element has no usable key") elif has($k | tostring) then error("array-object: duplicate key " + ($k | tostring)) else .[$k | tostring] = $e end);`},
	{"entries", `def entries($n): need("object"; "object-array") | to_entries | map(if (.value | type) == "object" then (if .value | has($n) then error("object-array: key column " + $n + " collides with a field") else {($n): .key} + .value end) elif $n == "value" then error("object-array: key column value collides with the value") else {($n): .key, value: .value} end);`},
}

type jqGen struct {
	used map[string]bool
	vars int
}

func (g *jqGen) use(names ...string) {
	for _, n := range names {
		g.used[n] = true
	}
	if g.used["keyby"] {
		g.used["get"], g.used["need"] = true, true
	}
	if g.used["entries"] {
		g.used["need"] = true
	}
}

func jqStr(s string) string {
	value := values.NewValue(values.ValueInput{Kind: values.StringKind, Scalar: values.NewScalar(values.ScalarInput{String: s})})
	quote, _ := formats.Encode(values.EncodeInput{Format: "json", Value: value})
	return strings.TrimSuffix(string(quote), "\n")
}

func isIdent(s string) bool {
	if s == "" {
		return false
	}
	for i, r := range s {
		if !(r == '_' || r >= 'a' && r <= 'z' || r >= 'A' && r <= 'Z' || i > 0 && r >= '0' && r <= '9') {
			return false
		}
	}
	return true
}

func jqKey(key string) string {
	if isIdent(key) {
		return key
	}
	return jqStr(key)
}

func jqPath(path path) string {
	var b strings.Builder
	for i := range path.Depth() {
		step, _ := path.At(i)
		key, isKey := step.Key()
		if isKey && isIdent(key) {
			b.WriteString("." + key)
			continue
		}
		if b.Len() == 0 {
			b.WriteByte('.')
		}
		b.WriteString(step.Text())
	}
	if b.Len() == 0 {
		return "."
	}
	return b.String()
}

func mustPath(text string) path {
	p, err := values.ParsePath(text)
	if err != nil {
		panic(err)
	}
	return p
}

func singlePart(segment values.Segment) path {
	return (path{}).Child(segment)
}
func synthesize(ops []step) (string, error) {
	g := &jqGen{used: map[string]bool{}}
	var stages, scoped []string
	var scope path
	var unsupported error
	flush := func() {
		if len(scoped) > 0 {
			stages = append(stages, jqPath(scope)+" |= ("+strings.Join(scoped, " | ")+")")
			scoped = nil
		}
	}
	for i, raw := range ops {
		op, err := values.NormalizeStep(raw)
		var st string
		switch {
		case err != nil:
			st = "error(" + jqStr(fmt.Sprintf("step %d (%s): %v", i+1, raw.Kind, err)) + ")"
		case op.Kind == "scope":
			flush()
			scope = op.Path
			if op.Mode == "select" {
				stages = append(stages, g.selectExpr(op.Path))
				scope = path{}
			}
			continue
		default:
			st = g.op(op)
			if st == "." {
				unsupported = errors.Join(unsupported, fmt.Errorf("step %d (%s): jq synthesis is unavailable for this operation", i+1, raw.Kind))
			}
		}
		if !scope.IsRoot() {
			scoped = append(scoped, st)
		} else {
			stages = append(stages, st)
		}
	}
	flush()
	if len(stages) == 0 {
		return ".", unsupported
	}
	return strings.Join(append(g.definitions(), strings.Join(stages, " | ")), " "), unsupported
}

func (g *jqGen) definitions() []string {
	var out []string
	for _, definition := range jqDefs {
		if text := definition.render(g.used); text != "" {
			out = append(out, text)
		}
	}
	return out
}

func (g *jqGen) selectExpr(p path) string {
	if p.IsConcrete() {
		if p.IsRoot() {
			return "."
		}
		g.use("get")
		return "get(" + jqPath(p) + ")"
	}
	var parts []string
	var keys path
	for i := range p.Depth() {
		s, _ := p.At(i)
		if !s.IsWildcard() {
			keys = keys.Child(s)
			continue
		}
		if !keys.IsRoot() {
			parts, keys = append(parts, "get("+jqPath(keys)+")"), path{}
		}
		parts = append(parts, "each")
	}
	if !keys.IsRoot() {
		parts = append(parts, "get("+jqPath(keys)+")")
	}
	g.use("get", "each")
	return "[" + strings.Join(parts, " | ") + "]"
}

func (g *jqGen) op(op step) string {
	switch op.Kind {
	case "project":
		return g.project(values.BuildProjection(op.Paths))
	case "flatten":
		root, err := values.FlattenSelection(op)
		if err != nil {
			return "error(" + jqStr(err.Error()) + ")"
		}
		return "[" + g.rows(root, false, op.Inner) + "]"
	case "array-object":
		g.use("keyby")
		return "keyby(" + jqPath(mustPath(op.Field)) + ")"
	case "object-array":
		g.use("entries")
		return "entries(" + jqStr(op.Name) + ")"
	case "wrap-object":
		return "{" + jqKey(op.Name) + ": .}"
	case "wrap-array":
		return "[.]"
	case "object-values":
		g.use("need")
		return `need("object"; "object-values") | [.[]]`
	case "object-keys":
		g.use("need")
		return `need("object"; "object-keys") | keys_unsorted`
	case "hoist", "nest", "group", "rename", "drop", "sort", "filter":
		return g.rowOperation(op)
	default:
		return g.restructure(op)
	}
}

func (g *jqGen) restructure(op step) string {
	switch op.Kind {
	case "coalesce":
		g.use("rows", "get")
		parts := make([]string, len(op.Fields))
		for i, f := range op.Fields {
			parts[i] = "get(" + jqPath(mustPath(f)) + ")"
		}
		return "rows((first(" + strings.Join(parts, ", ") + " | select(. != null and . != \"\" and . != [] and . != {})) // null) as $v | .[" + jqStr(op.Name) + "] = $v)"
	case "cast":
		if op.Mode == "json" && op.Field == "" {
			if op.Path.IsRoot() {
				return "fromjson"
			}
			return jqPath(op.Path) + " |= fromjson"
		}
	case "dedupe":
		g.use("need")
		keyExpr := "."
		if op.Field != "" {
			g.use("get")
			keyExpr = "get(" + jqPath(mustPath(op.Field)) + ")"
		}
		return "need(\"array\"; \"dedupe\") | reduce .[] as $e ({seen:{}, out:[]}; ($e | " + keyExpr + " | tojson) as $k | if .seen[$k] then . else .seen[$k] = true | .out += [$e] end) | .out"
	}
	return "."
}

func (g *jqGen) rowOperation(op step) string {
	col := func(k string) string { g.use("col"); return "col(" + jqStr(k) + ")" }
	switch op.Kind {
	case "hoist":
		return g.hoist(op)
	case "nest":
		return g.nest(op)
	case "group":
		g.use("need")
		by := "need(\"array\"; \"group\") | group_by(" + col(op.Field) + ")"
		if op.Mode == "object" {
			return by + " | reduce .[] as $g ({}; ($g[0] | " + col(op.Field) + " | tostring) as $k | if has($k) then error(\"group: two groups share the key \" + $k) else .[$k] = $g end)"
		}
		return by + " | map({" + jqKey(op.Field) + ": (.[0] | " + col(op.Field) + "), " + jqKey(op.Name) + ": .})"
	case "rename":
		g.use("rows")
		o, n := jqStr(op.Field), jqStr(op.Name)
		return "rows(if has(" + o + ") and has(" + n + ") then error(\"rename: column \" + " + n + " + \" already exists\") else with_entries(if .key == " + o + " then .key = " + n + " else . end) end)"
	case "drop":
		g.use("rows")
		return "rows(del(.[" + jqStr(op.Field) + "]))"
	case "sort":
		g.use("need")
		s := "need(\"array\"; \"sort\") | sort"
		if op.Field != "" {
			s += "_by(" + col(op.Field) + ")"
		}
		if op.Desc {
			s += " | reverse"
		}
		return s
	case "filter":
		g.use("need")
		return "need(\"array\"; \"filter\") | map(select(" + g.predicate(op) + "))"
	}
	return "."
}

func (g *jqGen) hoist(op step) string {
	g.use("rows")
	ck := jqStr(op.Field)
	if len(op.Fields) == 0 {
		return "rows(if has(" + ck + ") and (.[" + ck + "] | type == \"object\") then (.[" + ck + "] as $c | del(.[" + ck + "]) + $c) else . end)"
	}
	var dels, adds []string
	for _, f := range op.Fields {
		fk := jqStr(f)
		dels = append(dels, ".["+fk+"]")
		adds = append(adds, "(if $c | has("+fk+") then {"+jqKey(f)+": $c["+fk+"]} else {} end)")
	}
	return "rows(if has(" + ck + ") and (.[" + ck + "] | type == \"object\") then (.[" + ck + "] as $c | (.[" + ck + "] |= del(" + strings.Join(dels, ", ") + ")) | (if .[" + ck + "] == {} then del(.[" + ck + "]) else . end) + (" + strings.Join(adds, " + ") + ")) else . end)"
}

func (g *jqGen) nest(op step) string {
	g.use("rows")
	tk := jqStr(op.Name)
	selfMoved := false
	var dels, adds []string
	for _, f := range op.Fields {
		if f == op.Name {
			selfMoved = true
		}
		fk := jqStr(f)
		dels = append(dels, ".["+fk+"]")
		adds = append(adds, "(if $o | has("+fk+") then {"+jqKey(f)+": $o["+fk+"]} else {} end)")
	}
	base := "{}"
	if !selfMoved {
		base = `(if ($o | has(` + tk + `)) and ($o[` + tk + `] != null) then if ($o[` + tk + `] | type) == "object" then $o[` + tk + `] else error("nest: target " + ` + tk + ` + " is " + ($o[` + tk + `] | type) + ", not an object") end else {} end)`
	}
	return "rows(. as $o | " + base + " as $base | del(" + strings.Join(dels, ", ") + ") | .[" + tk + "] = ($base + " + strings.Join(adds, " + ") + "))"
}

func (g *jqGen) predicate(op step) string {
	q := jqStr(op.Query)
	target := "."
	if op.Field != "" {
		g.use("col")
		target = "col(" + jqStr(op.Field) + ")"
	}
	test := g.scalarTest(op, q)
	not := ""
	if op.Mode == "ne" {
		not = " | not"
	}
	if op.Field != "" && (op.Mode == "eq" || op.Mode == "ne") {
		return "(" + target + " | " + test + ")" + not
	}
	g.use("cells")
	src := "cells"
	if target != "." {
		src = target + " | cells"
	}
	return "any(" + src + "; " + test + ")" + not
}

func (g *jqGen) scalarTest(op step, q string) string {
	var test string
	switch op.Mode {
	case "substring":
		test = "tostring | ascii_downcase | contains(" + jqStr(values.ASCIILower(op.Query)) + ")"
	case "fuzzy":
		g.use("fuzzy")
		test = "tostring | ascii_downcase | fuzzy(" + jqStr(values.ASCIILower(op.Query)) + ")"
	case "regex":
		test = "tostring | test(" + q + ")"
	case "contains":
		test = "tostring | contains(" + q + ")"
	case "gt", "lt":
		cmp := map[string]string{"gt": ">", "lt": "<"}[op.Mode]
		test = "type == \"number\" and . " + cmp + " " + strings.TrimSpace(op.Query)
	case "eq", "ne":
		test = "tostring == " + q
		if _, ok := values.JSONNumber(op.Query); ok {
			test = "(" + test + " or (type == \"number\" and . == " + strings.TrimSpace(op.Query) + "))"
		}
	}
	return test
}

// project mirrors project(): terminals keep their value, objects keep the
// selected keys, arrays map their elements, anything else becomes null.
func (g *jqGen) project(n *values.Selection) string {
	if n.Terminal() {
		return "."
	}
	fields, idx, wild := g.projectionParts(n)
	if wild == "" && len(idx) > 0 {
		wild = "[" + strings.Join(idx, ", ") + "]"
	}
	obj := "{" + strings.Join(fields, ", ") + "}"
	switch {
	case len(fields) > 0 && wild != "":
		return "if type == \"object\" then " + obj + " elif type == \"array\" then " + wild + " else null end"
	case len(fields) > 0:
		g.use("obj")
		return "obj(" + obj + ")"
	case wild != "":
		g.use("arr")
		return "arr(" + wild + ")"
	}
	return "null"
}

func (g *jqGen) projectionParts(n *values.Selection) ([]string, []string, string) {
	var fields, idx []string
	wild := ""
	for i := range n.ChildCount() {
		k := n.Child(i)
		index, indexed := k.Segment().Index()
		key, _ := k.Segment().Key()
		switch {
		case k.Segment().IsWildcard():
			wild = "map(" + g.project(k) + ")"
		case indexed:
			idx = append(idx, fmt.Sprintf("(.[%d:%d][] | %s)", index, index+1, g.project(k)))
		case k.Terminal() && isIdent(key):
			fields = append(fields, key)
		default:
			sub := jqPath(singlePart(k.Segment()))
			if !k.Terminal() {
				sub = "(" + sub + " | " + g.project(k) + ")"
			}
			fields = append(fields, jqKey(key)+": "+sub)
		}
	}
	return fields, idx, wild
}

// rows mirrors (*transforms.Selection).rows: the row stream of n evaluated at n's value.
// Parts with arrays are bound to variables, first part outermost, and
// joined in column order. Nested is false only at the root.
func (g *jqGen) rows(n *values.Selection, nested, inner bool) string {
	var binds, segs, lit []string
	flush := func() {
		if len(lit) > 0 {
			segs, lit = append(segs, "{"+strings.Join(lit, ", ")+"}"), nil
		}
	}
	if n.Terminal() {
		lit = append(lit, jqKey(n.Column())+": .")
	}
	for i := range n.ChildCount() {
		k := n.Child(i)
		if !k.HasArray() {
			g.use("get")
			k.Terms(singlePart(k.Segment()), func(t *values.Selection, rel path) {
				lit = append(lit, jqKey(t.Column())+": get("+jqPath(rel)+")")
			})
			continue
		}
		flush()
		if n.ChildCount() == 1 && !n.Terminal() {
			return g.stream(k, nested, inner)
		}
		name := fmt.Sprintf("$r%d", g.vars)
		g.vars++
		binds = append(binds, g.stream(k, nested, inner)+" as "+name)
		segs = append(segs, name)
	}
	flush()
	if len(segs) == 0 {
		segs = []string{"{}"}
	}
	return strings.Join(append(binds, strings.Join(segs, " + ")), " | ")
}

// stream is the row stream of kid k, evaluated at its parent's value. An
// array below the root pads with a null row when it has none (left join).
func (g *jqGen) stream(k *values.Selection, nested, inner bool) string {
	if k.Segment().IsWildcard() {
		g.use("each")
		body := "each | " + g.rows(k, true, inner)
		if nested && !inner {
			g.use("left")
			pad, _ := formats.Encode(values.EncodeInput{Format: "json", Value: k.NullRow()})
			return "left(" + body + "; " + strings.TrimSuffix(string(pad), "\n") + ")"
		}
		return "(" + body + ")"
	}
	path := singlePart(k.Segment())
	for !k.Terminal() && k.ChildCount() == 1 && !k.Child(0).Segment().IsWildcard() {
		k = k.Child(0)
		path = path.Child(k.Segment())
	}
	g.use("get")
	return "(get(" + jqPath(path) + ") | " + g.rows(k, true, inner) + ")"
}
