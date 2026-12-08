package main

import (
	"slices"
	"strings"

	"ofam.dev/o-json/subsystems/values"
	"ofam.dev/ochazuke/core"
	"ofam.dev/ochazuke/traits"
	"ofam.dev/ochazuke/ui"
	"ofam.dev/ochazuke/widgets/bindings"
)

const (
	modeHelp       = "help"
	modeHelpFilter = "help-filter"
)

var helpCmdIDs = []string{"motion.down", "motion.up", "motion.top", "motion.bottom", "motion.page.down", "motion.page.up",
	"motion.half.down", "motion.half.up", "motion.scroll.down", "motion.scroll.up", "help.close",
	"filter.start", "filter.clear", "help.filter.insert", "help.filter.backspace", "help.filter.accept", "help.filter.cancel"}

func (a *App) helpOpen(s core.State, c core.Command) (core.State, []core.Effect) {
	f := s.ActiveFrame()
	mode := f.Mode
	if mode == "" {
		mode = "normal"
	}
	q := core.KeyQuery{Chain: ui.ContextChain(a.view(s), f.FocusID, nil), Mode: mode}
	help := a.catalog.help(a.km, q)
	help.Tree.MatchMode, help.Tree.PageSize = traits.MatchMode(a.match), a.helpRows()
	return openModal(s, modalHelp, modeHelp, help), nil
}

func (a *appCatalog) help(km *core.Keymap, q core.KeyQuery) *bindings.Help {
	row, _ := a.Definitions().ByKey(values.Ref{Kind: "help", ID: "bindings"})
	data := struct {
		Options bindings.HelpOptions `json:"options"`
		Labels  bindings.HelpLabels  `json:"labels"`
	}{Options: bindings.DefaultHelpOptions()}
	_ = row.Decode(&data)
	return bindings.NewHelp(km, []bindings.HelpSource{{Query: q}}, bindings.DefaultHelpLabels().Merge(data.Labels), data.Options)
}

func (a *App) helpCmd(s core.State, c core.Command) (core.State, []core.Effect) {
	m, _ := modalData(s, modalHelp).(*bindings.Help)
	if m == nil {
		return s, nil
	}
	switch c.ID {
	case "help.close":
		return closeModal(s, modalHelp), nil
	case "filter.start":
		return setModalMode(s, modalHelp, modeHelpFilter), nil
	case "filter.clear":
		m.Tree.Filter("", "")
	case "help.filter.insert":
		m.Tree.Filter(m.Tree.FilterQuery()+c.Arg("text"), "")
	case "help.filter.backspace":
		if query := []rune(m.Tree.FilterQuery()); len(query) > 0 {
			m.Tree.Filter(string(query[:len(query)-1]), "")
		}
	case "help.filter.accept":
		return setModalMode(s, modalHelp, modeHelp), nil
	case "help.filter.cancel":
		m.Tree.Filter("", "")
		return setModalMode(s, modalHelp, modeHelp), nil
	default:
		m.Tree.PageSize = a.helpRows()
		m.Tree.HandleCommand(c)
	}
	return s, nil
}

func (a *App) helpRows() int {
	return max(a.h*a.catalog.overlayPercent("help", "heightPct")/100-5, 1)
}

func setModalMode(s core.State, id, mode string) core.State {
	if i := slices.IndexFunc(s.Modals, func(f core.Frame) bool { return f.ID == id }); i >= 0 {
		s.Modals = slices.Clone(s.Modals)
		s.Modals[i].Mode = mode
	}
	return s
}

func (a *App) helpView(f core.Frame, m *bindings.Help) ui.ViewNode {
	view := m.View(modalHelp)
	view.Focusable = true
	kids := []ui.ViewNode{}
	query := m.Tree.FilterQuery()
	if f.Mode == modeHelpFilter || query != "" {
		line := "/" + query
		if f.Mode == modeHelpFilter {
			line += "▏"
		}
		kids = append(kids, textLine(line, "accent"))
	}
	kids = append(kids, view)
	if a.helpHints {
		hints := a.modeHints(f.Mode, append(view.ContextFrames(), core.ContextFrame{Scope: modeHelp}))
		width := max(a.w*a.catalog.overlayPercent("help", "widthPct")/100-4, 1)
		kids = append(kids, textLine(clipText(hints, width), "muted"))
	}
	return a.catalog.mountOverlay("help", kids...)
}

// modeHints resolves the declarations in the effective mode and context.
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
