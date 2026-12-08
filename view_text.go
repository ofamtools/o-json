package main

import (
	"fmt"
	"strconv"
	"strings"
	"unicode/utf8"

	"ofam.dev/ochazuke/traits"
	"ofam.dev/ochazuke/ui"
)

// --- pretty / KV document ------------------------------------------------------------

// lspan is a value's line range in a rendered document.
type lspan struct {
	path   Path
	lo, hi int
}

type textDoc struct {
	lines    []string
	spans    []lspan
	lineSpan []int          // innermost span starting (or, for closing lines, ending) on each line
	byPath   map[string]int // path string -> span index
}

func newTextDoc(lines []string, spans []lspan) *textDoc {
	d := &textDoc{lines: lines, spans: spans, lineSpan: make([]int, len(lines)), byPath: map[string]int{}}
	for i := range d.lineSpan {
		d.lineSpan[i] = -1
	}
	for i, sp := range spans {
		if sp.lo < len(lines) {
			d.lineSpan[sp.lo] = i
		}
		if _, dup := d.byPath[sp.path.String()]; !dup {
			d.byPath[sp.path.String()] = i
		}
	}
	for i, sp := range spans {
		if sp.hi < len(lines) && d.lineSpan[sp.hi] < 0 {
			d.lineSpan[sp.hi] = i
		}
	}
	return d
}

// prettyDoc renders v as indented JSON and maps every value to its lines.
func prettyDoc(v any) *textDoc {
	b, err := FormatJSON(v, true)
	if err != nil {
		return newTextDoc([]string{"error: " + err.Error()}, nil)
	}
	s := string(b)
	starts := lineStarts(s)
	var spans []lspan
	for _, sp := range scanJSON(s) {
		spans = append(spans, lspan{sp.path, lineOf(starts, sp.start), lineOf(starts, max(sp.end-1, sp.start))})
	}
	return newTextDoc(strings.Split(strings.TrimRight(s, "\n"), "\n"), spans)
}

// kvDoc renders v as one "path: value" line per leaf.
func kvDoc(v any) *textDoc {
	var lines []string
	var spans []lspan
	var walk func(v any, p Path)
	walk = func(v any, p Path) {
		i := len(spans)
		spans = append(spans, lspan{path: p, lo: len(lines)})
		if childCount(v) == 0 {
			name := p.String()
			lines = append(lines, name+": "+singleLine(valueText(v)))
		} else {
			eachChild(v, func(part PathPart, _ string, c any) { walk(c, pathJoin(p, part)) })
		}
		spans[i].hi = max(len(lines)-1, spans[i].lo)
	}
	walk(v, Path{})
	return newTextDoc(lines, spans)
}

// focusLines returns the focused value's line range in d.
func (d *textDoc) focusLines(focus Path) (int, int, bool) {
	for p := focus; ; p = p[:len(p)-1] {
		if i, ok := d.byPath[p.String()]; ok {
			return d.spans[i].lo, d.spans[i].hi, true
		}
		if len(p) == 0 {
			return 0, 0, false
		}
	}
}

func (d *textDoc) linePath(line int) (Path, bool) {
	for l := min(line, len(d.lineSpan)-1); l >= 0; l-- {
		if i := d.lineSpan[l]; i >= 0 {
			return d.spans[i].path, true
		}
	}
	return nil, false
}

// jsonTones colors one line of pretty JSON: keys, strings, numbers, literals.
func jsonTones(line string, base int) []ui.ToneSpan {
	var out []ui.ToneSpan
	rs := []rune(line)
	for i := 0; i < len(rs); {
		switch r := rs[i]; {
		case r == '"':
			j := i + 1
			for ; j < len(rs) && rs[j] != '"'; j++ {
				if rs[j] == '\\' {
					j++
				}
			}
			j = min(j+1, len(rs))
			tone := "success"
			if k := strings.TrimLeft(string(rs[j:]), " "); strings.HasPrefix(k, ":") {
				tone = "key"
			}
			out = append(out, ui.ToneSpan{From: base + i, To: base + j, Tone: tone})
			i = j
		case r == '-' || r >= '0' && r <= '9':
			j := i
			for j < len(rs) && strings.ContainsRune("-+.eE0123456789", rs[j]) {
				j++
			}
			out = append(out, ui.ToneSpan{From: base + i, To: base + j, Tone: "warning"})
			i = j
		case r == 't' || r == 'f' || r == 'n':
			j := i
			for j < len(rs) && rs[j] >= 'a' && rs[j] <= 'z' {
				j++
			}
			out = append(out, ui.ToneSpan{From: base + i, To: base + j, Tone: "info"})
			i = j
		default:
			i++
		}
	}
	return out
}

func previewDoc(preview treePreview, kv bool) *textDoc {
	vals := make([]any, len(preview.elements))
	for i, element := range preview.elements {
		vals[i] = element.value
	}
	d := prettyDoc(vals)
	if kv {
		d = kvDoc(vals)
	}
	spans := make([]lspan, 0, len(d.spans))
	for _, span := range d.spans {
		if len(span.path) == 0 || !span.path[0].Indexed {
			continue // the synthetic collection heading has no source identity
		}
		local := span.path
		root := preview.elements[local[0].Index].path
		span.path = pathJoin(root, span.path[1:]...)
		if kv && span.lo < len(d.lines) {
			if suffix, ok := strings.CutPrefix(d.lines[span.lo], local.String()+": "); ok {
				d.lines[span.lo] = span.path.String() + ": " + suffix
			}
		}
		spans = append(spans, span)
	}
	return newTextDoc(d.lines, spans)
}

func (a *App) prettyNode(w *window, b *Buffer, id string, width, height int, focus Path, focused, marked bool) (ui.ViewNode, string) {
	doc, focus, line, extra := a.prettyProjection(w, b, focus)
	return renderTextDoc(doc, w.kv, id, width, height, line, w.off, focused, marked, focus), extra
}

func (a *App) prettyProjection(w *window, b *Buffer, focus Path) (*textDoc, Path, int, string) {
	if preview, deep := a.deepTreePreview(b); deep {
		doc := previewDoc(preview, w.kv)
		focus = previewTextFocus(preview, focus)
		line, _, _ := doc.focusLines(focus)
		extra := fmt.Sprintf(" · %s · %d items", preview.pattern, len(preview.elements))
		return doc, focus, line, extra
	}
	return a.viewTextDoc(w, b), focus, w.line, ""
}

func previewTextFocus(preview treePreview, focus Path) Path {
	for _, element := range preview.elements {
		if pathHasPrefix(focus, element.path) {
			return focus
		}
	}
	for _, element := range preview.elements {
		if pathHasPrefix(element.path, focus) {
			return element.path
		}
	}
	return focus
}

func (a *App) viewTextDoc(w *window, b *Buffer) *textDoc {
	u := a.viewBufferUI(b)
	if u.doc != nil && u.dKey == u.dispKey+"|"+strconv.FormatBool(w.kv) {
		return u.doc
	}
	v := a.viewDisplay(b)
	if w.kv {
		return kvDoc(v)
	}
	return prettyDoc(v)
}

// prettyPathAt uses document line coordinates, independent of screen scroll.
func (a *App) prettyPathAt(w *window, b *Buffer, line int) (Path, bool) {
	d, _, _, _ := a.prettyProjection(w, b, a.dataFocus(w, b))
	return d.exactLinePath(line)
}

// prettyScreenPathAt resolves a line relative to the actual content rect.
func (a *App) prettyScreenPathAt(w *window, b *Buffer, localLine, height int) (Path, bool) {
	if localLine < 0 || localLine >= height {
		return nil, false
	}
	d, _, cursor, _ := a.prettyProjection(w, b, a.dataFocus(w, b))
	viewport := textViewport(d, cursor, w.off, height)
	return d.exactLinePath(viewport.Offset + localLine)
}

func (d *textDoc) exactLinePath(line int) (Path, bool) {
	if line < 0 || line >= len(d.lineSpan) || d.lineSpan[line] < 0 {
		return nil, false
	}
	return d.spans[d.lineSpan[line]].path, true
}

func textViewport(d *textDoc, line, offset, height int) traits.ViewportState {
	return traits.ViewportClamp(traits.ViewportState{
		Cursor: line, Offset: offset, Total: len(d.lines), Height: height,
	}, traits.ViewportConfig{})
}

func renderTextDoc(d *textDoc, kv bool, id string, width, height, line, offset int, focused, marked bool, focus Path) ui.ViewNode {
	lo, hi, ok := d.focusLines(focus)
	vp := textViewport(d, line, offset, height)
	var sb strings.Builder
	var spans []ui.ToneSpan
	pos := 0
	bg := "selected.inactive"
	if focused {
		bg = "selected"
	}
	for l := vp.Offset; l < min(len(d.lines), vp.Offset+height); l++ {
		text := clipText(d.lines[l], width)
		n := utf8.RuneCountInString(text)
		switch k := strings.Index(text, ": "); {
		case marked && ok && l >= lo && l <= hi:
			spans = append(spans, ui.ToneSpan{From: pos, To: pos + max(n, 1), Tone: "text", Bg: bg})
		case !kv:
			spans = append(spans, jsonTones(text, pos)...)
		case k > 0:
			spans = append(spans, ui.ToneSpan{From: pos, To: pos + utf8.RuneCountInString(text[:k]), Tone: "key"})
		}
		sb.WriteString(text + "\n")
		pos += n + 1
	}
	node := textLine(strings.TrimSuffix(sb.String(), "\n"), "text")
	node.ID, node.Props["spans"] = id, spans
	return node
}
