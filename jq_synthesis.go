package main

import (
	"fmt"
	"strings"

	"ofam.dev/o-json/subsystems/queries"
	"ofam.dev/o-json/subsystems/values"
)

func jqStr(s string) string { return quoteKey(s) }

// jqKey is an object key: bare when it is an identifier.
func jqKey(k string) string {
	if isIdent(k) {
		return k
	}
	return jqStr(k)
}

// jqPath is the jq path expression of p; wildcards are "[]".
func jqPath(p Path) string {
	var b strings.Builder
	for _, s := range p {
		if !s.Array && !s.Indexed && isIdent(s.Key) {
			b.WriteString("." + s.Key)
			continue
		}
		if b.Len() == 0 {
			b.WriteByte('.')
		}
		switch {
		case s.Array:
			b.WriteString("[]")
		case s.Indexed:
			fmt.Fprintf(&b, "[%d]", s.Index)
		default:
			b.WriteString("[" + jqStr(s.Key) + "]")
		}
	}
	if b.Len() == 0 {
		return "."
	}
	return b.String()
}

// SynthesizeJQ preserves the jq program emitted for an existing recipe.
func SynthesizeJQ(ops []Operation) string {
	if err := registerDefaultQueries(); err != nil {
		return "error(" + jqStr(err.Error()) + ")"
	}
	program, _ := queries.Generate(values.RecipeInput{Steps: operationSteps(ops)})
	return program
}
