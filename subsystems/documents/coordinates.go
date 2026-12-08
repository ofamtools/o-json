package documents

import (
	"sort"
	"strings"
	"unicode/utf8"
)

// linePos turns byte offsets into 1-based line and rune column.
type linePos struct {
	raw   string
	lines []int // offset of each line start
}

func newLinePos(raw string) linePos {
	lines := []int{0}
	for i := 0; i < len(raw); i++ {
		if raw[i] == '\n' {
			lines = append(lines, i+1)
		}
	}
	return linePos{raw: raw, lines: lines}
}

func (lp linePos) at(off int) (line, col int) {
	n := sort.Search(len(lp.lines), func(i int) bool { return lp.lines[i] > off })
	start := lp.lines[n-1]
	return n, utf8.RuneCountInString(lp.raw[start:off]) + 1
}

// fenceSpans are the content spans of ``` (or ~~~) fenced blocks and their
// languages.
type fenceSpans []fenceSpan

type fenceSpan struct {
	start, end int
	lang       string
}

func (f fenceSpan) contains(offset int) bool { return offset >= f.start && offset < f.end }
func (f fenceSpan) language() string         { return f.lang }

func fenceRanges(raw string) fenceSpans {
	var out fenceSpans
	open, marker, lang := -1, "", ""
	for start := 0; start < len(raw); {
		end := strings.IndexByte(raw[start:], '\n')
		next := len(raw)
		if end >= 0 {
			end += start
			next = end + 1
		} else {
			end = len(raw)
		}
		line := strings.TrimRight(raw[start:end], "\r")
		t := strings.TrimLeft(line, " ")
		if len(line)-len(t) <= 3 {
			switch {
			case open < 0 && (strings.HasPrefix(t, "```") || strings.HasPrefix(t, "~~~")):
				marker = t[:3]
				open = next
				lang = strings.TrimSpace(strings.TrimLeft(t, marker[:1]))
				if f := strings.Fields(lang); len(f) > 0 {
					lang = f[0]
				}
			case open >= 0 && strings.HasPrefix(t, marker) && strings.TrimSpace(strings.TrimLeft(t, marker[:1])) == "":
				out = append(out, fenceSpan{start: open, end: start, lang: lang})
				open = -1
			}
		}
		start = next
	}
	return out
}

// lang is the language of the fence holding off ("" when none, or when the
// fence names no language).
func (fs fenceSpans) lang(off int) string {
	for _, f := range fs {
		if f.contains(off) {
			return f.language()
		}
	}
	return ""
}
