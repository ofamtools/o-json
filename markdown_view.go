package main

import (
	"fmt"
	"maps"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"

	"ofam.dev/ochazuke/config"
	"ofam.dev/ochazuke/core"
	"ofam.dev/ochazuke/ui"
	"ofam.dev/ochazuke/widgets/markdown"
)

// View 6 (Markdown), the nested-type decorations of Structure and the
// Nested view (badges, the inline parsed preview), the facts the data
// panes carry about the focused value, and value.expand.
//
// What is drawn comes from data: the badge icons are documents.icons, the
// detectors are the nested.* settings, and the keys that act on a string
// holding JSON are guarded in bindings by facts.embedded, not in Go.

// scopeMarkdown is view 6's binding scope (the widget's own scope name).
const scopeMarkdown = "markdown"

// nestedUI are the nested.badges and nested.inline settings, each an
// opt-out: off, Structure and the Nested view look as they did before.
type nestedUI struct {
	badges bool // badges on rows whose string holds JSON or Markdown
	inline bool // parsed children of a JSON string under it in the Nested view
}

func readNestedUI(set *config.Settings) nestedUI {
	return nestedUI{badges: set.Bool("nested.badges", true), inline: set.Bool("nested.inline", true)}
}

// embeddedNames are the short names the badges use after the kind's icon.
var embeddedNames = map[string]string{EmbeddedMarkdown: "md", EmbeddedJSON: "json"}

// inlineMax is the most parsed children the inline preview lists.
const inlineMax = 8

// mdState is one window's Markdown reader: the widget model and the
// source it was built for.
type mdState struct {
	m    *markdown.Model
	src  string
	from string // buffer and path the source came from
}

// embedded is what the string v holds under the nested.* settings.
func (a *App) embedded(v any) (string, any) {
	s, ok := v.(string)
	if !ok {
		return EmbeddedNone, nil
	}
	return DetectEmbedded(s, a.docs.set.nested)
}

// embeddedBadge is the badge of a value whose string holds another
// document ("¶ md", "⧉ json"), "" otherwise or with nested.badges off.
func (a *App) embeddedBadge(v any) string {
	if !a.nestedUI.badges {
		return ""
	}
	kind, _ := a.embedded(v)
	if kind == EmbeddedNone {
		return ""
	}
	return strings.TrimSpace(a.docs.set.icons[kind] + " " + embeddedNames[kind])
}

// addBadge appends badge to a tree node's badge.
func addBadge(n map[string]any, badge string) {
	if badge == "" {
		return
	}
	if old, _ := n["badge"].(string); old != "" {
		badge = old + "  " + badge
	}
	n["badge"] = badge
}

// decorateSchema is the Structure hook: a string field whose sample holds
// another document gets its badge.
func (a *App) decorateSchema(n map[string]any, s *Schema) {
	addBadge(n, a.embeddedBadge(s.Sample))
}

// decorateNested is the Nested view hook for the row of value v: the badge
// and, for a string holding JSON with nested.inline on, its parsed children
// as dimmed rows under it. It returns how many rows it added; the caller
// maps each to the string's own path, so the cursor treats them as part of
// that row.
func (a *App) decorateNested(n map[string]any, v any) int {
	addBadge(n, a.embeddedBadge(v))
	if !a.nestedUI.inline {
		return 0
	}
	kind, parsed := a.embedded(v)
	if kind != EmbeddedJSON {
		return 0
	}
	icon := a.docs.set.icons[EmbeddedJSON]
	var kids []any
	eachChild(parsed, func(_ PathPart, name string, c any) {
		if len(kids) < inlineMax {
			kids = append(kids, map[string]any{"label": strings.TrimSpace(icon + " " + name + nodeSummary(c)), "tone": "muted", "badge": "parsed"})
		}
	})
	if extra := childCount(parsed) - len(kids); extra > 0 {
		kids = append(kids, map[string]any{"label": fmt.Sprintf("… %d more", extra), "tone": "muted"})
	}
	if len(kids) == 0 {
		return 0
	}
	n["children"], n["expanded"] = kids, true
	return len(kids)
}

// skipAttached moves a cursor that landed on a row attached to the row it
// came from (same path: an inline preview row) past those rows, in the
// direction it moved.
func skipAttached(rows []Path, from, to int) int {
	if from < 0 || from >= len(rows) || to == from {
		return to
	}
	step := 1
	if to < from {
		step = -1
	}
	at := rows[from].String()
	for to >= 0 && to < len(rows) && rows[to].String() == at {
		to += step
	}
	if to < 0 || to >= len(rows) {
		return from
	}
	return to
}

// valueFacts adds the facts a pane carries about the focused value of b:
// facts.embedded ("json", "markdown" or "") for binding when guards.
func (a *App) valueFacts(b *Buffer, facts map[string]any) map[string]any {
	out := maps.Clone(facts)
	if out == nil {
		out = map[string]any{}
	}
	x, _ := AtPath(a.display(b), a.bufUI(b).focus)
	out["embedded"], _ = a.embedded(x)
	return out
}

// markdownSource is what view 6 shows for b: the focused string; the text
// itself for a buffer read as text (or that is not JSON) focused at the
// root; any other value as a JSON code block. detected says whether the
// shown text was detected as Markdown.
func (a *App) markdownSource(b *Buffer) (src, where string, detected bool) {
	focus := a.bufUI(b).focus
	v, ok := AtPath(a.display(b), focus)
	switch s, str := v.(string); {
	case str:
		return s, focus.String(), looksLikeMarkdown(s)
	case len(focus) == 0 && (b.Extracted || !ok || v == nil) && b.RawText != "":
		return b.RawText, "text", looksLikeMarkdown(b.RawText)
	}
	out, err := FormatJSON(v, true)
	if err != nil {
		return err.Error(), focus.String(), false
	}
	return "```json\n" + strings.TrimRight(string(out), "\n") + "\n```", focus.String(), false
}

// markdownModel is window w's reader, rebuilt when the source changes and
// scrolled to the top when the focus moves to another value.
func (a *App) markdownModel(w *window, b *Buffer, rows int) (*markdown.Model, string, bool) {
	src, where, detected := a.markdownSource(b)
	from := fmt.Sprint(b.ID, " ", where)
	if w.md == nil {
		w.md = &mdState{m: markdown.New("", src), src: src, from: from}
	}
	if w.md.from != from {
		w.md.m.Offset, w.md.from = 0, from
	}
	if w.md.src != src {
		w.md.m.SetSource(src)
		w.md.src = src
	}
	w.md.m.PageSize, w.md.m.Title = rows, where
	return w.md.m, where, detected
}

// markdownNode is view 6: the focused string rendered through
// widgets/markdown, titled with where it came from; text that was not
// detected as Markdown is rendered anyway and the title says so.
func (a *App) markdownNode(w *window, b *Buffer, id string, rows int) (ui.ViewNode, string) {
	m, where, detected := a.markdownModel(w, b, rows)
	title := fmt.Sprintf("%d %s · %s · %s", viewMarkdown, viewNames[viewMarkdown], bufName(b), where)
	if !detected {
		title += " · not detected"
	}
	if h, ok := m.CurrentHeading(); ok {
		title += " · " + h.Text
	}
	root := m.View(id)
	body := root
	if !m.ShowTOC && len(root.Children) == 1 { // the window is the panel: drop the widget's own border
		body = root.Children[0]
		body.ID, body.Facts, body.CacheKey = id, root.Facts, root.CacheKey
		for _, bd := range root.Badges {
			title += " · " + bd.Text
		}
	}
	body.Box = fillBox()
	return body, title
}

// markdownMotion scrolls view 6: the standard motions and ] ] / [ [
// (motion.block.next/prev: the next or previous heading).
func (a *App) markdownMotion(s core.State, c core.Command) (core.State, []core.Effect) {
	if w := a.active(); w.md != nil {
		w.md.m.HandleCommand(c)
	}
	return s, nil
}

// markdownCmd runs a widgets/markdown command on the active window's
// reader: the outline, heading jumps, links and code-block yank.
func (a *App) markdownCmd(s core.State, c core.Command) (core.State, []core.Effect) {
	w := a.active()
	if w.md == nil {
		return s, nil
	}
	act, _ := w.md.m.HandleCommand(c)
	switch act.Kind {
	case markdown.ActionYank:
		return s, a.copyText(act.Text, "code block")
	case markdown.ActionOpen:
		return s, a.openLink(act.Target)
	}
	if c.ID == markdown.CmdLinkOpen || c.ID == markdown.CmdCodeYank {
		a.info("nothing to " + map[bool]string{true: "open", false: "copy"}[c.ID == markdown.CmdLinkOpen] + " here")
	}
	return s, nil
}

// openerFor is the system opener for URLs (open, xdg-open), nil when there
// is none. Tests swap it.
var openerFor = func() func(string) error {
	tool := "xdg-open"
	if runtime.GOOS == "darwin" {
		tool = "open"
	}
	path, err := exec.LookPath(tool)
	if err != nil {
		return nil
	}
	return func(target string) error { return exec.Command(path, target).Start() }
}

// openLink opens a link: a URL with the system opener, a file path
// (relative to the buffer's file) as a new buffer through file.load.
func (a *App) openLink(target string) []core.Effect {
	if strings.Contains(target, "://") || strings.HasPrefix(target, "mailto:") {
		if open := openerFor(); open != nil {
			if err := open(target); err != nil {
				a.fail("open " + target + ": " + err.Error())
			} else {
				a.info("opened " + target)
			}
			return nil
		}
		a.info("no opener found; copied the link")
		return a.copyText(target, "link")
	}
	path, _, _ := strings.Cut(target, "#")
	if !filepath.IsAbs(path) {
		base := a.cwd
		if p := a.cur().Path; p != "" {
			base = filepath.Dir(p)
		}
		path = filepath.Join(base, path)
	}
	return []core.Effect{dispatch("file.load", map[string]any{"path": path})}
}

// valueExpand (value.expand {path}) replaces a string holding JSON with its
// parsed value: a cast {path, mode: json} pipeline step, so history.undo
// takes it back, y j shows fromjson and recipes replay it. Bindings guard
// its key with facts.embedded == "json"; from the palette any string is
// tried and a failure says why.
func (a *App) valueExpand(s core.State, c core.Command) (core.State, []core.Effect) {
	p := a.curUI().focus
	if arg := c.Arg("path"); arg != "" {
		q, err := ParsePath(arg)
		if err != nil {
			a.fail("value.expand: " + err.Error())
			return s, nil
		}
		p = q
	}
	a.applyAt(nil, Operation{Kind: "cast", Path: p, Mode: "json"})
	return s, nil
}

// markdownBindings are view 6's heading keys: ] ] and [ [ run the standard
// block motions, which the reader reads as the next and previous heading.
func markdownBindings() []core.Binding {
	var out []core.Binding
	for _, r := range [][3]string{{"] ]", "motion.block.next", "next"}, {"[ [", "motion.block.prev", "previous"}} {
		bd := keyBind("normal", r[0], r[1], "", nil)
		bd.Scope, bd.Hint = scopeMarkdown, "Markdown view: "+r[2]+" heading"
		out = append(out, bd)
	}
	return out
}
