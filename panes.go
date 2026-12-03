package main

import (
	"fmt"
	"maps"
	"strconv"
	"strings"

	"ofam.dev/ochazuke/core"
	"ofam.dev/ochazuke/ui"
)

// Panes are the focusable nodes of the page: the structure tree and one
// node per data window (and any node a later pane adds). The focused one is
// a.focusID, which sync writes into the page frame's FocusID. The order
// tab and shift+tab cycle in is ochazuke's: the layout's focus order of the
// Focusable nodes, so a pane that is not shown is not in the cycle.

// scopeTree is the structure tree's binding scope.
const scopeTree = "tree"

// focusEngine runs ochazuke's own focus commands (focus.next, focus.prev,
// focus.left, ..., focus.to) over a copy of the state, so o-json moves the
// focus exactly as the library does and then syncs its mode.
var focusEngine = core.NewEngine(nil)

var focusCmds = []string{core.CmdFocusNext, core.CmdFocusPrev, core.CmdFocusLeft, core.CmdFocusRight,
	core.CmdFocusUp, core.CmdFocusDown, core.CmdFocusTo}

// winIndex is i for the node winNode(i), else -1.
func winIndex(id string) int {
	n, ok := strings.CutPrefix(id, "win")
	if !ok {
		return -1
	}
	i, err := strconv.Atoi(n)
	if err != nil || i < 0 {
		return -1
	}
	return i
}

// paneScope is the binding scope of a pane node, read from the node itself
// (its Scope in the last laid-out view tree), "" when no such pane is shown.
// Any Focusable node with a Scope and paneFacts is a pane (the prompt and
// modals are not), so a new pane needs no line here.
func (a *App) paneScope(id string) string { return a.scopes[id] }

// relayout records the scope of every focusable node of the current view
// tree. sync runs it after each handler, so focus checks see the panes the
// next frame draws. While the tree is being built, paneScope answers from
// the previous layout.
func (a *App) relayout() {
	scopes := map[string]string{}
	var walk func(n *ui.ViewNode)
	walk = func(n *ui.ViewNode) {
		if _, pane := n.Facts["pane"]; pane && n.Focusable && n.ID != "" && n.Scope != "" {
			scopes[n.ID] = n.Scope
		}
		for i := range n.Children {
			walk(&n.Children[i])
		}
	}
	a.layoutOnly = true
	root := a.view(core.State{Width: a.w, Height: a.h})
	a.layoutOnly = false
	walk(&root)
	a.scopes = scopes
}

// focusScope is the binding scope of the focused pane.
func (a *App) focusScope() string { return a.paneScope(a.focusID) }

// setFocus focuses a pane node; a data window becomes the active window.
func (a *App) setFocus(id string) {
	a.focusID = id
	if i := winIndex(id); i >= 0 && i < len(a.wins) {
		a.win = i
	}
}

// adoptFocus takes a focus the frame got outside o-json's handlers (a mouse
// press, a focus.* command) before a handler runs.
func (a *App) adoptFocus(s core.State) {
	if id := s.Pages[pageID].FocusID; id != a.focusID && a.paneScope(id) != "" {
		a.setFocus(id)
	}
}

// settleFocus keeps the focus on a pane that is shown: a focused data window
// follows the active window (window commands move it), and a pane that is
// gone hands the focus to the active window.
func (a *App) settleFocus() {
	if winIndex(a.focusID) >= 0 || a.paneScope(a.focusID) == "" {
		a.focusID = winNode(a.win)
	}
}

// focusBuiltin runs one of ochazuke's focus commands on the page frame.
func (a *App) focusBuiltin(s core.State, c core.Command) (core.State, []core.Effect) {
	t := s
	t.Modals, t.Pages, t.ActivePage = nil, maps.Clone(s.Pages), pageID
	f := t.Pages[pageID]
	f.FocusID = a.focusID
	t.Pages[pageID] = f
	r := focusEngine.Step(t, nil, core.CommandEvent{Command: c})
	if id := r.State.Pages[pageID].FocusID; a.paneScope(id) != "" {
		a.setFocus(id)
	}
	return s, nil
}

// paneToggle (pane.toggle {delta}) moves the focus delta panes along the
// drawn order: tab is 1, shift+tab -1; a count multiplies it.
func (a *App) paneToggle(s core.State, c core.Command) (core.State, []core.Effect) {
	delta := 1
	if d, ok := intArg(c.Args["delta"]); ok {
		delta = d
	}
	n, id := delta*c.Times(), core.CmdFocusNext
	if n < 0 {
		n, id = -n, core.CmdFocusPrev
	}
	if n == 0 {
		return s, nil
	}
	return a.focusBuiltin(s, core.Command{ID: id, Count: n})
}

// paneFocus (pane.focus {pane}) focuses the pane whose node's facts name it
// (facts.pane), preferring the active one when several do (split windows).
func (a *App) paneFocus(s core.State, c core.Command) (core.State, []core.Effect) {
	name := c.Arg("pane")
	id := paneNode(a.view(s), name)
	if id == "" {
		a.info(fmt.Sprintf("no %q pane is shown", name))
		return s, nil
	}
	a.setFocus(id)
	return s, nil
}

// paneNode is the focusable node whose facts.pane is name: the first with
// facts.active, else the first in drawing order.
func paneNode(root ui.ViewNode, name string) string {
	first := ""
	var walk func(n *ui.ViewNode) string
	walk = func(n *ui.ViewNode) string {
		if n.Focusable && n.Facts["pane"] == name {
			if n.Facts["active"] == true {
				return n.ID
			}
			if first == "" {
				first = n.ID
			}
		}
		for i := range n.Children {
			if id := walk(&n.Children[i]); id != "" {
				return id
			}
		}
		return ""
	}
	if id := walk(&root); id != "" {
		return id
	}
	return first
}

// paneFacts are the facts every pane node carries: its name for pane.focus
// and whether it is the active one of its kind. Binding when guards read
// them as facts.pane and facts.active.
func paneFacts(facts map[string]any, name string, active bool) map[string]any {
	out := maps.Clone(facts)
	if out == nil {
		out = map[string]any{}
	}
	out["pane"], out["active"] = name, active
	return out
}

// scopeHint answers a command run outside the scope its keys bind in (from
// the palette or the CLI): it names the scope instead of doing nothing.
func (a *App) scopeHint(scope string) hfn {
	return func(s core.State, c core.Command) (core.State, []core.Effect) {
		a.info(fmt.Sprintf("%s works in the %s pane: focus it first", c.ID, scope))
		return s, nil
	}
}

// cmdScopes maps each user command to the scope column of its cmdTable row.
func cmdScopes() map[string]string {
	out := map[string]string{}
	for _, c := range cmdTable {
		if c[4] != "" {
			out[c[0]] = c[4]
		}
	}
	return out
}

// intArg reads an integer argument given as a Go int, a JSON number or a
// numeric string.
func intArg(v any) (int, bool) {
	switch x := v.(type) {
	case int:
		return x, true
	case int64:
		return int(x), true
	case float64:
		return int(x), true
	case string:
		n, err := strconv.Atoi(x)
		return n, err == nil
	}
	return 0, false
}
