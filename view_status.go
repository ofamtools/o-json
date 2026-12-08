package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"strconv"
	"strings"
	"unicode/utf8"

	"ofam.dev/ochazuke/core"
	"ofam.dev/ochazuke/ui"
)

func (a *App) titleLine(g geom) ui.ViewNode {
	b := a.cur()
	name := b.Name
	if name == "" {
		name = "[No Name]"
	}
	mode, tone := " READ-ONLY ", "badge"
	if b.Editable {
		mode, tone = " EDIT ", "badge.warning"
	}
	line := fmt.Sprintf(" o-json · %s", name)
	if b.Dirty {
		line += " [+]"
	}
	line += fmt.Sprintf(" · buffer %d of %d · ", a.bufPos(b), len(a.ring.List()))
	from := utf8.RuneCountInString(line)
	line += mode
	n := textLine(clipText(line, g.w), "title")
	n.Props["spans"] = []ui.ToneSpan{{From: from, To: from + utf8.RuneCountInString(mode), Tone: tone}}
	return n
}

func (a *App) bufPos(b *Buffer) int {
	for i, x := range a.ring.List() {
		if x.ID == b.ID {
			return i + 1
		}
	}
	return 0
}

func (a *App) chipLines(g geom) []ui.ViewNode {
	state, tone := "", "muted"
	switch {
	case a.jq.running:
		state = "running… · "
	case a.jq.err != "":
		state, tone = a.jq.err+" · ", "warning"
	case a.jq.ready:
		state = "ready · enter opens buffer · "
	}
	line1 := textLine(clipText(" "+state+"Tab/ctrl+b stage picker · esc closes", g.w), tone)
	var parts []string
	for _, c := range jqChips {
		parts = append(parts, c.key+" "+c.short)
	}
	line2 := textLine(clipText(" "+strings.Join(parts, "  "), g.w), "info")
	return []ui.ViewNode{line1, line2}
}

func (a *App) infoLine(s core.State, g geom) ui.ViewNode {
	b := a.cur()
	var parts []string
	if n := len(b.Pipeline); n > 0 {
		var kinds []string
		for _, op := range b.Pipeline {
			kinds = append(kinds, op.Kind)
		}
		parts = append(parts, "pipeline "+strings.Join(kinds, " › "))
	}
	if a.inner {
		parts = append(parts, "inner join")
	}
	if a.reader != nil {
		parts = append(parts, "reader "+a.reader.Name)
	}
	parts = append(parts, "match "+a.match)
	tone := "muted"
	if b.ParseErr != nil {
		parts = append(parts, parseStatus(b.RawText, b.ParseErr))
		tone = "warning"
	}
	if in := s.Input; in.Count != nil || len(in.Prefix) > 0 {
		p := strings.Join(in.Prefix, " ")
		if in.Count != nil {
			p = strconv.Itoa(*in.Count) + " " + p
		}
		parts = append(parts, "pending "+strings.TrimSpace(p))
	}
	return textLine(clipText(" "+strings.Join(parts, " · "), g.w), tone)
}

// parseStatus says where raw stops being valid JSON, for example
// "incomplete JSON: line 1, col 9" while a value is still being typed.
func parseStatus(raw string, perr error) string {
	off, what := len(raw), "incomplete JSON"
	d := json.NewDecoder(strings.NewReader(raw))
	for {
		var x any
		err := d.Decode(&x)
		if err == nil {
			continue
		}
		var se *json.SyntaxError
		if errors.As(err, &se) {
			off, what = min(max(int(se.Offset)-1, 0), len(raw)), "invalid JSON"
		} else if errors.Is(err, io.EOF) && perr != nil {
			return "invalid JSON: " + singleLine(perr.Error())
		}
		break
	}
	starts := lineStarts(raw)
	l := lineOf(starts, off)
	col := utf8.RuneCountInString(raw[starts[l]:off]) + 1
	return fmt.Sprintf("%s: line %d, col %d", what, l+1, col)
}

func (a *App) statusLine(g geom) ui.ViewNode {
	if a.status != "" {
		return textLine(clipText(" "+singleLine(a.status), g.w), a.tone)
	}
	hint := " ? help · : commands · 1-4 views · tab pane · space select · F flatten · / filter · J jq · u undo · ctrl+e edit · q quit"
	return textLine(clipText(hint, g.w), "muted")
}
