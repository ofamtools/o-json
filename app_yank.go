package main

import (
	"context"
	"ofam.dev/o-json/subsystems/values"
	"ofam.dev/o-json/subsystems/workspace"
	"ofam.dev/ochazuke/core"
	"strings"
)

// --- clipboard -------------------------------------------------------------------------------

func shQuote(s string) string { return "'" + strings.ReplaceAll(s, "'", `'\''`) + "'" }

func (a *App) yank(s core.State, c core.Command) (core.State, []core.Effect) {
	b := a.cur()
	u := a.bufUI(b)
	var text, what string
	switch c.ID {
	case "yank.jq":
		expr := SynthesizeJQ(a.visualPipeline(b))
		if expr == "" {
			expr = "."
		}
		cmd := "jq "
		if b.JSONL || b.Extracted && topDocs(b.Docs) > 1 {
			cmd = "jq -s " // the pipeline sees JSONL (and several documents) as one array
		}
		text, what = cmd+shQuote(expr), "jq command"
		if b.Extracted && b.Path != "" {
			// jq cannot read the text around the documents: list their values first
			text = "o-json documents --nested=false --values " + shQuote(b.Path) + " | " + text
		} else if b.Path != "" {
			text += " " + shQuote(b.Path)
		}
	case "yank.path":
		text, what = u.focus.String(), "path"
	default:
		x, _ := AtPath(a.display(b), u.focus)
		out, err := FormatJSON(x, true)
		if err != nil {
			a.fail(err.Error())
			return s, nil
		}
		text, what = strings.TrimRight(string(out), "\n"), "value at "+u.focus.String()
	}
	return s, a.copyText(text, what)
}

// copyText puts text in the register and, with a clipboard tool, on the
// system clipboard; what names it in the status.
func (a *App) copyText(text, what string) []core.Effect {
	_, _ = a.workspace.Dispatch(context.Background(), workspace.Input{
		Register: &values.Register{Text: text, Kind: what},
	})
	if !a.copyEnabled {
		a.info("yanked the " + what + " to the register (no clipboard tool): " + clipText(singleLine(text), 60))
		return nil
	}
	a.info("yanked the " + what + ": " + clipText(singleLine(text), 60))
	return []core.Effect{core.AsyncEffect{Slot: "clipboard", Command: "clipboard.done", Run: func(ctx context.Context) (any, error) {
		_, err := a.workspace.Dispatch(ctx, workspace.Input{
			Clipboard: workspace.Clipboard{Action: workspace.ClipboardWrite, Text: text},
		})
		return nil, err
	}}}
}

func (a *App) clipDone(s core.State, c core.Command) (core.State, []core.Effect) {
	if err, _ := c.Args["error"].(error); err != nil {
		a.warn("clipboard: " + err.Error() + " (kept in the register)")
	}
	return s, nil
}
