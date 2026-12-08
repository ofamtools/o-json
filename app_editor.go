package main

import (
	"fmt"
	"ofam.dev/ochazuke/core"
	"ofam.dev/ochazuke/widgets/input"
	"strings"
	"unicode/utf8"
)

// ensureEditor (re)seeds window w's editor when it has none, shows another
// buffer, or the buffer text changed elsewhere (another window, undo).
func (a *App) ensureEditor(w *window, b *Buffer) {
	if w.ed != nil && w.edBuf == b.ID && w.edRaw == b.RawText {
		return
	}
	text, base := b.RawText, Path{}
	w.edAt, w.edLen, w.edPath = 0, len(text), "$"
	focus := a.bufUI(b).focus
	if w.sub {
		if sp, ok := deepestSpan(scanJSON(b.RawText), focus); ok && sp.start <= sp.end && sp.end <= len(b.RawText) {
			text, base, w.edAt, w.edLen, w.edPath = b.RawText[sp.start:sp.end], sp.path, sp.start, sp.end-sp.start, sp.path.String()
		}
	}
	if w.format != "" {
		if v, err := ParseJSON(text); err == nil {
			if out, err := FormatJSON(v, w.format == "pretty"); err == nil {
				text = strings.TrimRight(string(out), "\n")
			}
		}
	}
	w.ed, w.edRaw, w.edBuf = input.New(text, true), b.RawText, b.ID
	// Put the cursor on the focused value's first byte: the exact key span
	// when the text has it, else the deepest span along the focus path.
	rel := focus[min(len(base), len(focus)):]
	if sp, ok := deepestSpan(scanJSON(text), rel); ok && sp.start <= len(text) {
		moveEditor(w.ed, text, utf8.RuneCountInString(text[:sp.start]))
	}
}

// deepestSpan is the span of the longest path in spans that is a prefix of
// p (p itself when the text holds it).
func deepestSpan(spans []jspan, p Path) (jspan, bool) {
	best := -1
	for i, sp := range spans {
		if pathHasPrefix(p, sp.path) && (best < 0 || len(sp.path) > len(spans[best].path)) {
			best = i
		}
	}
	if best < 0 {
		return jspan{}, false
	}
	return spans[best], true
}

// moveEditor puts the editor's cursor on rune offset off of text.
func moveEditor(ed *input.Model, text string, off int) {
	rs := []rune(text)
	line, col := 0, 0
	for _, r := range rs[:min(off, len(rs))] {
		if r == '\n' {
			line, col = line+1, 0
		} else {
			col++
		}
	}
	if line > 0 {
		ed.HandleCommand(core.Command{ID: "motion.down", Count: line})
	}
	if col > 0 {
		ed.HandleCommand(core.Command{ID: "motion.right", Count: col})
	}
}

// editorKey forwards a key to the raw editor. A read-only buffer refuses any
// key that would change the text or start inserting.
func (a *App) editorKey(s core.State, c core.Command) (core.State, []core.Effect) {
	w := a.active()
	b := a.buf(w.buf)
	a.ensureEditor(w, b)
	before, at := w.ed.Value(), w.ed.Cursor()
	w.ed.HandleInput(c.Arg("key"), c.Arg("text"))
	after := w.ed.Value()
	if !b.Editable && (after != before || w.ed.Mode() == input.ModeInsert) {
		w.ed = input.New(before, true)
		moveEditor(w.ed, before, at)
		a.warn("READ-ONLY: ctrl+e enables editing (the file is never written until you save)")
		return s, nil
	}
	if after != before {
		a.writeBack(w, b, after)
		clear(w.rawFolds)
	} else if w.ed.Mode() == input.ModeInsert && len(w.rawFolds) > 0 {
		line := cursorLine(after, w.ed.Cursor())
		for _, blk := range findJSONBlocks(after) {
			if line >= blk.openLine && line <= blk.closeLine {
				delete(w.rawFolds, blk.openLine)
			}
		}
	}
	return s, nil
}

func (a *App) writeBack(w *window, b *Buffer, text string) {
	raw := text
	if w.sub {
		if w.edAt+w.edLen > len(b.RawText) {
			w.ed = nil
			return
		}
		raw = b.RawText[:w.edAt] + text + b.RawText[w.edAt+w.edLen:]
		w.edLen = len(text)
	}
	b.SetRaw(raw)
	w.edRaw = b.RawText
	a.touch(b)
}

// startScratch shows b's raw text, focused and already inserting, so typing
// { or [ starts a document.
func (a *App) startScratch(b *Buffer) {
	w := a.active()
	w.buf, w.view, w.ed, a.focusID = b.ID, viewRaw, nil, winNode(a.win)
	a.ensureEditor(w, b)
	w.ed.HandleKey("i")
}

func (a *App) rawCmd(s core.State, c core.Command) (core.State, []core.Effect) {
	w := a.active()
	if w.view != viewRaw {
		a.info("raw view only (4)")
		return s, nil
	}
	b := a.buf(w.buf)
	if c.ID == "raw.scope" {
		w.sub, w.ed = !w.sub, nil
		return s, nil
	}
	w.format = map[string]string{"": "pretty", "pretty": "minified", "minified": ""}[w.format]
	w.ed = nil
	a.ensureEditor(w, b)
	if t := w.ed.Value(); b.Editable && w.format != "" && t != b.RawText[w.edAt:w.edAt+w.edLen] {
		a.writeBack(w, b, t)
		a.note("raw text " + w.format)
	} else if w.format != "" {
		a.info("showing " + w.format + " · READ-ONLY keeps the file as is")
	}
	return s, nil
}

func (a *App) rawFoldCmd(s core.State, c core.Command) (core.State, []core.Effect) {
	w := a.active()
	if w.view != viewRaw {
		a.info("raw view only (4)")
		return s, nil
	}
	b := a.buf(w.buf)
	a.ensureEditor(w, b)
	if w.rawFolds == nil {
		w.rawFolds = map[int]bool{}
	}
	text := w.ed.Value()
	blocks := findJSONBlocks(text)
	if len(blocks) == 0 {
		a.info("no multi-line JSON blocks to fold (press = to pretty-print)")
		return s, nil
	}
	switch c.ID {
	case "raw.fold.all":
		n := 0
		for _, blk := range blocks {
			if blk.depth >= 1 {
				w.rawFolds[blk.openLine] = true
				n++
			}
		}
		if n == 0 {
			for _, blk := range blocks {
				w.rawFolds[blk.openLine] = true
				n++
			}
		}
		a.info(fmt.Sprintf("folded %d JSON blocks · zR unfolds all", n))
	case "raw.fold.none":
		clear(w.rawFolds)
		a.info("unfolded all JSON blocks")
	default:
		line := cursorLine(text, w.ed.Cursor())
		blk, ok := enclosingBlock(blocks, line)
		if !ok {
			a.info("no enclosing JSON block on this line")
			return s, nil
		}
		switch c.ID {
		case "raw.fold.close":
			w.rawFolds[blk.openLine] = true
		case "raw.fold.open":
			delete(w.rawFolds, blk.openLine)
		case "raw.fold.toggle":
			if w.rawFolds[blk.openLine] {
				delete(w.rawFolds, blk.openLine)
			} else {
				w.rawFolds[blk.openLine] = true
			}
		}
	}
	return s, nil
}
