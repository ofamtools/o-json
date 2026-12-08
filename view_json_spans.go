package main

import (
	"encoding/json"
	"slices"
	"sort"
	"strings"
)

// --- JSON spans --------------------------------------------------------------------

// jspan is one value of a JSON text: its path and byte range.
type jspan struct {
	path       Path
	start, end int
}

// scanJSON lists every complete value of s in document order. It is best
// effort and always ends: at the first syntax error it stops, keeping the
// values that completed before it and dropping the unfinished ones around
// it, so every span is a whole value. Several top-level values (JSONL) are
// indexed.
func scanJSON(s string) []jspan {
	var out []jspan
	i := 0
	ws := func() {
		for i < len(s) && (s[i] == ' ' || s[i] == '\t' || s[i] == '\n' || s[i] == '\r') {
			i++
		}
	}
	str := func() (string, bool) {
		start := i
		for i++; i < len(s) && s[i] != '"'; i++ {
			if s[i] == '\\' {
				i++
			}
		}
		if i >= len(s) {
			i = len(s)
			return "", false
		}
		i++
		var k string
		return k, json.Unmarshal([]byte(s[start:i]), &k) == nil
	}
	var val func(p Path) bool
	val = func(p Path) bool {
		ws()
		if i >= len(s) {
			return false
		}
		n := len(out)
		out = append(out, jspan{path: p, start: i})
		ok := true
		switch c := s[i]; c {
		case '{', '[':
			closer := byte('}')
			if c == '[' {
				closer = ']'
			}
			i++
			ws()
			for k := 0; ok && i < len(s) && s[i] != closer; k++ {
				if k > 0 {
					// Members are separated by exactly one comma.
					if s[i] != ',' {
						ok = false
						break
					}
					i++
					ws()
				}
				part := pathIdx(k)
				if c == '{' {
					var key string
					if i >= len(s) || s[i] != '"' {
						ok = false
						break
					}
					if key, ok = str(); !ok {
						break
					}
					part = pathKey(key)
					if ws(); i >= len(s) || s[i] != ':' {
						ok = false
						break
					}
					i++
				}
				ok = val(pathJoin(p, part))
				ws()
			}
			if ok && i < len(s) {
				i++
			} else {
				ok = false
			}
		case '"':
			_, ok = str()
		default:
			start := i
			for i < len(s) && !strings.ContainsRune(",]}[{:\" \t\r\n", rune(s[i])) {
				i++
			}
			ok = i > start
		}
		if !ok {
			// Drop this unfinished value; its finished children stay.
			out = slices.Delete(out, n, n+1)
			return false
		}
		out[n].end = i
		return true
	}
	tops := 0
	for k := 0; ; k++ {
		if ws(); i >= len(s) || !val(Path{pathIdx(k)}) {
			break
		}
		tops++
	}
	if tops <= 1 {
		// One document, finished or not: paths start at its root.
		out = slices.DeleteFunc(out, func(sp jspan) bool { return sp.path[0].Index != 0 })
		for j := range out {
			out[j].path = out[j].path[1:]
		}
	}
	return out
}

func lineStarts(s string) []int {
	out := []int{0}
	for i := 0; i < len(s); i++ {
		if s[i] == '\n' {
			out = append(out, i+1)
		}
	}
	return out
}

func lineOf(starts []int, off int) int { return max(sort.SearchInts(starts, off+1)-1, 0) }
