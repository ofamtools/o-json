package main

import (
	"slices"
	"strconv"
	"strings"

	"ofam.dev/ochazuke/core"
	"ofam.dev/ochazuke/traits"
	"ofam.dev/ochazuke/ui"
	"ofam.dev/ochazuke/widgets/table"
)

// The ? window lists the bindings that resolve where it was opened (the
// library's bindings.HelpView). A table.Model owns its cursor, window and
// filter, so its motions, paging and / filter are the library's own: the
// window only routes commands to the model and draws it.

const (
	modeHelp       = "help"
	modeHelpFilter = "help-filter" // typing the help window's / filter
)

type helpModal struct {
	q core.KeyQuery
	t *table.Model
}

// helpCmdIDs are the commands the help window answers; its footer lists
// the keys bound to them.
var helpCmdIDs = []string{"motion.down", "motion.up", "motion.top", "motion.bottom", "motion.page.down", "motion.page.up",
	"motion.half.down", "motion.half.up", "motion.scroll.down", "motion.scroll.up", "help.close",
	"filter.start", "filter.clear", "help.filter.insert", "help.filter.backspace", "help.filter.accept", "help.filter.cancel"}

// helpBindings are the help window's rows: close keys, the library's
// standard motions and its filter trait rows, and the filter line.
func helpBindings() []core.Binding {
	closeRow := keyBind(modeHelp, "esc", "help.close", "", nil)
	closeRow.Hint = "Close help"
	out := []core.Binding{closeRow, keyBind(modeHelp, "q", "help.close", "", nil), keyBind(modeHelp, "?", "help.close", "", nil)}
	for _, k := range [][2]string{{"down", "motion.down"}, {"up", "motion.up"}, {"pgdown", "motion.page.down"}, {"pgup", "motion.page.up"}, {"home", "motion.top"}, {"end", "motion.bottom"}} {
		out = append(out, keyBind(modeHelp, k[0], k[1], "", nil))
	}
	out = append(out, traits.DefaultTraitBindings(modeHelp, traits.TraitFilter)...)
	accept := keyBind(modeHelpFilter, "enter", "help.filter.accept", "", nil)
	accept.Hint = "Keep the filter"
	cancel := keyBind(modeHelpFilter, "esc", "help.filter.cancel", "", nil)
	cancel.Hint = "Clear the filter"
	out = append(out, accept, cancel,
		classBind(modeHelpFilter, core.ClassPrintable, "help.filter.insert"), classBind(modeHelpFilter, core.ClassPaste, "help.filter.insert"),
		keyBind(modeHelpFilter, "backspace", "help.filter.backspace", "", nil),
		keyBind(modeHelpFilter, "down", "motion.down", "", nil), keyBind(modeHelpFilter, "ctrl+n", "motion.down", "", nil),
		keyBind(modeHelpFilter, "up", "motion.up", "", nil), keyBind(modeHelpFilter, "ctrl+p", "motion.up", "", nil))
	return append(out, core.StandardBindings(modeHelp)...)
}

func (a *App) helpOpen(s core.State, c core.Command) (core.State, []core.Effect) {
	f := s.ActiveFrame()
	mode := f.Mode
	if mode == "" {
		mode = "normal"
	}
	q := core.KeyQuery{Chain: ui.ContextChain(a.view(s), f.FocusID, nil), Mode: mode}
	t := helpTable(a.help.HelpView(modalHelp, q))
	t.MatchMode, t.PageSize = table.MatchMode(a.match), a.helpRows()
	return openModal(s, modalHelp, modeHelp, &helpModal{q: q, t: t}), nil
}

// helpTable rebuilds the rows bindings.HelpView drew as a stateful table.
// Workaround: the library returns only the drawn node; a stateful help
// model there would remove this.
func helpTable(n ui.ViewNode) *table.Model {
	var cols []table.Column
	colsIn, _ := n.Props["columns"].([]any)
	for _, c := range colsIn {
		m, _ := c.(map[string]any)
		col := table.Column{}
		col.Key, _ = m["key"].(string)
		col.Title, _ = m["title"].(string)
		col.Width, _ = m["width"].(int)
		col.Align, _ = m["align"].(string)
		cols = append(cols, col)
	}
	var rows []table.Row
	rowsIn, _ := n.Props["rows"].([]any)
	for i, r := range rowsIn {
		cells, _ := r.([]any)
		row := table.Row{ID: strconv.Itoa(i), Cells: map[string]any{}}
		for j, c := range cols {
			if j < len(cells) {
				row.Cells[c.Key] = cells[j]
			}
		}
		rows = append(rows, row)
	}
	return table.New(cols, rows)
}

func (a *App) helpCmd(s core.State, c core.Command) (core.State, []core.Effect) {
	m, _ := modalData(s, modalHelp).(*helpModal)
	if m == nil {
		return s, nil
	}
	switch c.ID {
	case "help.close":
		return closeModal(s, modalHelp), nil
	case "filter.start":
		return setModalMode(s, modalHelp, modeHelpFilter), nil
	case "filter.clear":
		m.t.Filter("", "")
	case "help.filter.insert":
		m.t.Filter(m.t.Query+c.Arg("text"), "")
	case "help.filter.backspace":
		if r := []rune(m.t.Query); len(r) > 0 {
			m.t.Filter(string(r[:len(r)-1]), "")
		}
	case "help.filter.accept":
		return setModalMode(s, modalHelp, modeHelp), nil
	case "help.filter.cancel":
		m.t.Filter("", "")
		return setModalMode(s, modalHelp, modeHelp), nil
	default:
		m.t.PageSize = a.helpRows()
		m.t.HandleCommand(c)
	}
	return s, nil
}

// helpRows is the table rows the help overlay shows (85% of the screen,
// less its frame, header and footer).
func (a *App) helpRows() int { return max(a.h*85/100-5, 1) }

func setModalMode(s core.State, id, mode string) core.State {
	if i := slices.IndexFunc(s.Modals, func(f core.Frame) bool { return f.ID == id }); i >= 0 {
		s.Modals = slices.Clone(s.Modals)
		s.Modals[i].Mode = mode
	}
	return s
}

func (a *App) helpView(f core.Frame, m *helpModal) ui.ViewNode {
	tv := m.t.View(modalHelp)
	kids := []ui.ViewNode{}
	if f.Mode == modeHelpFilter || m.t.Query != "" {
		line := "/" + m.t.Query
		if f.Mode == modeHelpFilter {
			line += "▏"
		}
		kids = append(kids, textLine(line, "accent"))
	}
	kids = append(kids, tv)
	if a.helpHints {
		hints := a.modeHints(f.Mode, append(tv.ContextFrames(), core.ContextFrame{Scope: modeHelp}))
		kids = append(kids, textLine(clipText(hints, max(a.w*85/100-4, 1)), "muted"))
	}
	return ui.ViewNode{ID: "help.overlay", Kind: ui.KindOverlay, Scope: modeHelp, Title: "Help · keys active where you were",
		Props: map[string]any{"widthPct": 85, "heightPct": 85}, Children: kids}
}

// modeHints lists "key hint" for each binding of mode that runs a command
// the help window answers, has a hint and wins its keys under chain now:
// the footer comes from the bindings.
func (a *App) modeHints(mode string, chain []core.ContextFrame) string {
	if a.km == nil {
		return ""
	}
	var out []string
	seen := map[string]bool{}
	for _, b := range a.bindings {
		if b.Mode != mode || b.Hint == "" || len(b.Keys) == 0 || seen[b.Command] || !slices.Contains(helpCmdIDs, b.Command) {
			continue
		}
		q := core.KeyQuery{Chain: chain, Mode: mode}
		var res core.Resolution
		for _, k := range b.Keys {
			q.Key, q.Text = k, core.KeyText(k)
			res = a.km.Resolve(q)
			q.Input = res.Input
		}
		if res.Outcome == core.Matched && res.Command != nil && res.Command.ID == b.Command {
			seen[b.Command] = true
			out = append(out, strings.Join(b.Keys, " ")+" "+strings.ToLower(b.Hint))
		}
	}
	return strings.Join(out, " · ")
}
