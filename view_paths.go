package main

import (
	"slices"
	"strings"
)

// --- paths ---------------------------------------------------------------------

// The canonical index and wildcard steps come from ParsePath, so the app
// builds paths exactly the way the engine reads them.
var idxPart, wildPart = PathPart{Array: true, Indexed: true}, PathPart{Array: true}

func init() {
	if p, err := ParsePath("$[0]"); err == nil && len(p) == 1 {
		idxPart = p[0]
	}
	if p, err := ParsePath("$[]"); err == nil && len(p) == 1 {
		wildPart = p[0]
	}
}

func pathIdx(i int) PathPart     { p := idxPart; p.Index = i; return p }
func pathKey(k string) PathPart  { return PathPart{Key: k} }
func isWildPart(p PathPart) bool { return p.Array && !p.Indexed }
func isKeyPart(p PathPart) bool  { return !p.Array && !p.Indexed }
func pathJoin(p Path, q ...PathPart) Path {
	out := make(Path, 0, len(p)+len(q))
	return append(append(out, p...), q...)
}

// partMatch reports whether pattern step a matches concrete step b; a
// wildcard matches any index.
func partMatch(a, b PathPart) bool {
	switch {
	case isWildPart(a):
		return b.Array || b.Indexed
	case a.Indexed || b.Indexed:
		return a.Indexed && b.Indexed && a.Index == b.Index
	}
	return a.Key == b.Key && a.Array == b.Array
}

func pathHasPrefix(p, prefix Path) bool {
	if len(prefix) > len(p) {
		return false
	}
	for i := range prefix {
		if !partMatch(prefix[i], p[i]) {
			return false
		}
	}
	return true
}

// wildPath turns every index into a wildcard: the schema path of a value.
func wildPath(p Path) Path {
	out := slices.Clone(p)
	for i := range out {
		if out[i].Indexed {
			out[i] = wildPart
		}
	}
	return out
}

// resolvePath returns the longest concrete prefix of p that exists in v,
// with each wildcard resolved to the first element that has the rest.
func resolvePath(v any, p Path) Path {
	out := Path{}
	for i, pp := range p {
		if isWildPart(pp) {
			arr, _ := v.([]any)
			if len(arr) == 0 {
				return out
			}
			pick := 0
			for j, e := range arr {
				if _, ok := AtPath(e, p[i+1:]); ok {
					pick = j
					break
				}
			}
			out, v = append(out, pathIdx(pick)), arr[pick]
			continue
		}
		nv, ok := AtPath(v, Path{pp})
		if !ok {
			return out
		}
		out, v = append(out, pp), nv
	}
	return out
}

// deepArrayFor reports whether schema path tp refers to an array nested inside
// one or more outer arrays (e.g. orders[].items, orders[].items[],
// orders[].items[].sku, orders[].tags[]). It returns the wildcard array path
// and its element collection path.
func deepArrayFor(s *Schema, tp Path) (arrRoot, elemPath Path, ok bool) {
	if s != nil && hasWild(tp) {
		if n := s.Find(tp); n != nil && (n.Type == "array" || n.Types["array"] > 0) {
			return slices.Clone(tp), tp.Child(wildPart), true
		}
	}
	for k := len(tp) - 1; k >= 0; k-- {
		if isWildPart(tp[k]) {
			if hasWild(tp[:k]) {
				return slices.Clone(tp[:k]), slices.Clone(tp[:k+1]), true
			}
			return nil, nil, false
		}
	}
	return nil, nil, false
}

// columnName joins the key steps of p with dots, the flattened column name.
func columnName(p Path) string {
	var parts []string
	for _, pp := range p {
		if isKeyPart(pp) {
			parts = append(parts, pp.Key)
		}
	}
	return strings.Join(parts, ".")
}

// --- values ----------------------------------------------------------------------
