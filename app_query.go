package main

import (
	"fmt"
	"ofam.dev/o-json/subsystems/values"
	"ofam.dev/ochazuke/core"
	"ofam.dev/ochazuke/widgets/input"
	"ofam.dev/ochazuke/widgets/picker"
	"strings"
)

// jqChips are the interactive builder stages the jq bar can append via shortcut
// or the Tab/ctrl+b stage picker. %[1]s is the focused field's jq path, %[2]s
// its name as a jq string.
type jqChipDef struct {
	key, name, short, label, desc, tmpl string
}

var jqChips = []jqChipDef{
	{"alt+f", "filter", "filter", "filter", "Keep elements where the focused field is non-null", " | map(select(%[1]s != null))"},
	{"alt+s", "select", "select", "project/select", "Keep only the focused or marked fields on each element", " | map({%[2]s: %[1]s})"},
	{"alt+l", "flatten", "flatten", "flatten", "Extract and flatten the focused nested array across elements", " | [.[] | %[1]s] | flatten"},
	{"alt+o", "sort_by", "sort_by", "sort_by", "Sort elements ascending by the focused field", " | sort_by(%[1]s)"},
	{"alt+g", "group_by", "group_by", "group_by", "Group elements sharing the same focused field value", " | group_by(%[1]s)"},
	{"alt+k", "keys", "keys", "keys", "List the object keys of the current result", " | keys"},
	{"alt+u", "unique_by", "unique_by", "unique_by", "Keep one element per distinct value of the focused field", " | unique_by(%[1]s)"},
	{"alt+c", "count", "count", "count/length", "Count the elements or keys in the current result", " | length"},
}

// jqStageSnippet builds the jq snippet for stage ch using the focused field
// (or all Space-marked fields for project/select).
func (a *App) jqStageSnippet(ch jqChipDef) string {
	switch ch.name {
	case "keys", "count":
		return ch.tmpl
	case "select":
		u := a.curUI()
		if len(u.sel) > 0 {
			cols := columnNames(u.sel)
			parts := make([]string, len(u.sel))
			for i, p := range u.sel {
				rel := p
				for k := len(p) - 1; k >= 0; k-- {
					if isWildPart(p[k]) {
						rel = p[k+1:]
						break
					}
				}
				if len(rel) == 0 {
					parts[i] = jqKey(cols[i]) + ": ."
				} else {
					parts[i] = jqKey(cols[i]) + ": " + jqPath(rel)
				}
			}
			return " | map({" + strings.Join(parts, ", ") + "})"
		}
	}
	field, jp := a.chipField()
	return fmt.Sprintf(ch.tmpl, jp, jqStr(field))
}

// chipPath is the jq path of a field fieldCtx named: a table column is one
// literal key (flattened names hold dots), any other field a nested path.
func (a *App) chipPath(field string) string {
	if a.focusScope() == viewScopes[viewTable] {
		return jqPath(Path{pathKey(field)})
	}
	if p, err := ParsePath(field); err == nil && len(p) > 0 {
		return jqPath(p)
	}
	return jqPath(Path{pathKey(field)})
}

func (a *App) jqOpen(s core.State, c core.Command) (core.State, []core.Effect) {
	// The bar starts from what the data view shows: the pipeline plus a
	// field selection not yet kept with p.
	expr := SynthesizeJQ(a.visualPipeline(a.cur()))
	if expr == "" {
		expr = "."
	}
	a.openPrompt("jq", "jq", expr, nil, "")
	a.jq.ok, a.jq.err = false, ""
	return s, []core.Effect{a.jqEffect(expr)}
}

// jqInput is the text jq reads: the buffer text, or the last valid value
// when the text is JSONL or does not parse (the same input the pipeline
// and its synthesized jq see).
func jqInput(b *Buffer) string {
	if b.ParseErr == nil && !b.JSONL && !b.Extracted {
		return b.RawText
	}
	out, err := FormatJSON(b.Value, false)
	if err != nil {
		return b.RawText
	}
	return string(out)
}

// jqEffect starts jq in slot "jq"; a newer query cancels the running one.
// Until its result arrives the bar is not ready, so enter never takes the
// result of an older query; the last result stays on screen meanwhile.
func (a *App) jqEffect(expr string) core.Effect {
	a.jq.ready, a.jq.running, a.jq.expr = false, true, expr
	a.info("jq running · " + clipText(singleLine(expr), 60))
	a.jq.gen++
	e := JQEffectFor(values.QueryInput{
		Slot: a.jqSlot(), Generation: a.jq.gen, Revision: a.cur().Revision(),
		Raw: jqInput(a.cur()), Expression: expr,
	})
	if e.Command == "" {
		e.Command = JQResultCommand
	}
	return e
}

func (a *App) jqSlot() values.QuerySlot {
	return values.QuerySlot{Session: a.sessionID, Pane: paneRef(winNode(a.win)), Buffer: bufferRef(a.cur()), Purpose: "jq"}
}

func (a *App) jqChip(s core.State, c core.Command) (core.State, []core.Effect) {
	p := a.prompt
	if p == nil || p.kind != "jq" {
		return s, nil
	}
	for _, ch := range jqChips {
		if ch.name == c.Arg("chip") {
			p.ed = input.New(p.ed.Value()+a.jqStageSnippet(ch), false)
			p.ed.HandleKey("A")
			break
		}
	}
	return s, []core.Effect{a.jqEffect(p.ed.Value())}
}

func (a *App) jqBuilder(s core.State, c core.Command) (core.State, []core.Effect) {
	p := a.prompt
	if p == nil || p.kind != "jq" {
		return s, nil
	}
	var items []picker.Item
	for _, ch := range jqChips {
		snip := a.jqStageSnippet(ch)
		items = append(items, picker.Item{
			ID:       ch.name,
			Title:    fmt.Sprintf("%s (%s)  %s", ch.label, ch.key, strings.TrimSpace(snip)),
			Subtitle: ch.desc,
			Keywords: []string{ch.name, ch.label, ch.key, ch.desc, snip},
		})
	}
	m := picker.New("jq Builder · append stage", items)
	m.Scope, m.Placeholder = "pick", "filter stages by name or jq snippet"
	return openModal(s, modalPick, "pick", &pickModal{kind: "jqbuilder", m: m}), nil
}

// chipField is the focused field's name and jq path, read with the prompt
// closed (fieldCtx looks at the pane and view), "id" when none is focused.
func (a *App) chipField() (string, string) {
	p := a.prompt
	a.prompt = nil
	defer func() { a.prompt = p }()
	_, field, _ := a.fieldCtx()
	if field == "" {
		field = "id"
	}
	return field, a.chipPath(field)
}

func (a *App) jqResult(s core.State, c core.Command) (core.State, []core.Effect) {
	p := a.prompt
	if p == nil || p.kind != "jq" {
		return s, nil
	}
	result, ok := queryCompletion(c.Args["value"])
	if !ok || result.Expression != a.jq.expr || !a.currentQuery(result.Token) {
		return s, nil
	}
	v, err := result.Value, errOr(result.Err, c.Args["error"])
	a.jq.seq++
	a.jq.running = false
	if e, _ := err.(error); e != nil {
		a.jq.ok, a.jq.err = false, singleLine(e.Error())
		a.warn(a.jq.err)
		return s, nil
	}
	a.jq.ok, a.jq.ready, a.jq.val, a.jq.err, a.jq.token = true, true, v, "", result.Token
	a.info("jq result" + nodeSummary(v) + " · enter opens it as a buffer · esc closes")
	return s, nil
}

func (a *App) currentQuery(token values.RunToken) bool {
	return token.Slot() == a.jqSlot() && token.Generation() == a.jq.gen && token.Revision().Equal(a.cur().Revision())
}

func queryCompletion(value any) (JQResult, bool) {
	switch result := value.(type) {
	case JQResult:
		return result, true
	case *JQResult:
		if result != nil {
			return *result, true
		}
	}
	return JQResult{}, false
}

func errOr(e error, other any) any {
	if e != nil {
		return e
	}
	return other
}
