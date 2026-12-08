package main

import (
	tea "charm.land/bubbletea/v2"
	"ofam.dev/ochazuke/core"
	otea "ofam.dev/ochazuke/tea"
	"ofam.dev/ochazuke/ui"
	"ofam.dev/ochazuke/widgets/input"
	"ofam.dev/ochazuke/widgets/pathpicker"
	"ofam.dev/ochazuke/widgets/picker"
	"slices"
)

// --- engine -------------------------------------------------------------------------------

type hfn func(s core.State, c core.Command) (core.State, []core.Effect)

// wrap clears the last status on user commands, runs f and syncs focus and
// mode.
func (a *App) wrap(f hfn) core.Handler {
	return func(s core.State, c core.Command) core.StepResult {
		a.w, a.h = s.Width, s.Height
		a.adoptFocus(s)
		if c.Actor.Kind == "user" {
			a.prevConfirm, a.confirm = a.confirm, ""
			a.status, a.tone = "", ""
		}
		b, before := a.cur(), a.curUI().focus.String()
		s, eff := f(s, c)
		if a.pendingSelection == nil && b == a.cur() && before != a.curUI().focus.String() {
			a.selectData(a.curUI().focus)
		}
		a.prevConfirm = ""
		return core.Next(a.sync(s), eff...)
	}
}

func openModal(s core.State, id, mode string, data any) core.State {
	s = closeModal(s, id)
	s.Modals = append(slices.Clone(s.Modals), core.Frame{ID: id, Kind: core.FrameModal, Mode: mode, FocusID: id, Data: data})
	return s
}

func closeModal(s core.State, id string) core.State {
	if i := slices.IndexFunc(s.Modals, func(f core.Frame) bool { return f.ID == id }); i >= 0 {
		s.Modals = slices.Delete(slices.Clone(s.Modals), i, i+1)
	}
	return s
}

func modalData(s core.State, id string) any {
	if i := slices.IndexFunc(s.Modals, func(f core.Frame) bool { return f.ID == id }); i >= 0 {
		return s.Modals[i].Data
	}
	return nil
}

// dispatch runs c through the engine after this step, with the same guards
// as a key.
func dispatch(id string, args map[string]any) core.Effect {
	return core.CustomEffect{Kind: "dispatch", Data: core.Command{ID: id, Args: args, Source: "palette", Actor: core.Actor{Kind: "user"}}}
}

var motionIDs = []string{"motion.down", "motion.up", "motion.left", "motion.right", "motion.top", "motion.bottom", "motion.start", "motion.end",
	"motion.page.down", "motion.page.up", "motion.half.down", "motion.half.up"}

func (a *App) engine() *core.Engine {
	e := core.NewEngine(a.km)
	scopes := a.commandScopes
	// A command whose cmdTable row names a scope runs there; anywhere else
	// it says where it works.
	h := func(id string, f hfn) {
		if scope := scopes[id]; scope != "" {
			e.HandleScope(scope, id, a.wrap(f))
			f = a.scopeHint(scope)
		}
		e.Handle(id, a.wrap(f))
	}
	for _, id := range []string{core.CmdPageOpen, core.CmdPageNext, core.CmdPagePrev, core.CmdModalClose} {
		h(id, a.pageBuiltin)
	}
	for _, id := range []string{"prompt.key", "prompt.accept", "prompt.cancel"} {
		e.HandleScope("property-edit", id, a.wrap(a.propertyInput))
	}
	for _, id := range focusCmds {
		h(id, a.focusBuiltin)
	}
	for _, id := range motionIDs {
		for scope, f := range map[string]hfn{"tree": a.treeMotion, "table": a.tableMotion, "nested": a.nestedMotion, "pretty": a.prettyMotion, "reader": a.readerMotion, scopeMarkdown: a.markdownMotion, scopeDocs: a.docsMotion, "pick": a.pickCmd, "files": a.filesCmd} {
			e.HandleScope(scope, id, a.wrap(f))
		}
	}
	for i, id := range []string{"view.table", "view.nested", "view.pretty", "view.raw", "view.reader", "view.markdown"} {
		h(id, a.setView(i+1))
	}
	for _, id := range []string{"motion.block.next", "motion.block.prev"} {
		e.HandleScope(scopeMarkdown, id, a.wrap(a.markdownMotion))
	}
	for id, f := range map[string]hfn{
		"reader.select": a.readerSelect, "reader.toggle.thinking": a.readerToggleBool("thinking"),
		"reader.toggle.tools": a.readerToggleBool("tools"), "reader.filter.tools": a.readerFilterOpen,
		"reader.set": func(s core.State, c core.Command) (core.State, []core.Effect) {
			a.activateReader(c.Arg("name"))
			return s, nil
		},
		"recipe.save": a.recipeSave, "recipe.load": a.recipeLoad,
		"pane.toggle": a.paneToggle, "pane.focus": a.paneFocus, "pane.enter": a.paneEnter, "select.toggle": a.selectToggle, "select.clear": a.selectClear,
		"select.project": a.project, "flatten": a.flatten, "flatten.inner": a.innerToggle, "shape.keyby": a.shape, "shape.entries": a.shape,
		"shape.convert": a.shapeConvert, "shape.group": a.shape, "shape.hoist": a.shapeHoist, "shape.nest": a.shapeNest, "shape.transfer": a.shapeTransfer,
		"column.rename": a.shape, "column.drop": a.shape, "sort.cycle": a.sortCycle,
		"filter.all": a.filterOpen, "filter.field": a.filterOpen, "filter.mode": a.modeCycle, "jq.open": a.jqOpen, "jq.chip": a.jqChip, "jq.builder": a.jqBuilder,
		"jq.result": a.jqResult, "yank.jq": a.yank, "yank.path": a.yank, "yank.value": a.yank, "clipboard.done": a.clipDone,
		"history.undo": a.history, "history.redo": a.history, "edit.toggle": a.editToggle, "file.save": a.save, "file.saveas": a.save,
		"file.write": a.write, "file.open": a.filesOpen, "file.load": a.load, "buffer.new": a.bufferCmd, "buffer.next": a.bufferCmd,
		"buffer.prev": a.bufferCmd, "buffer.alt": a.bufferCmd, "buffer.switch": a.bufferCmd, "buffer.pick": a.bufferPick,
		"window.split": a.windowCmd, "window.next": a.windowCmd, "window.close": a.windowCmd, "window.only": a.windowCmd,
		"raw.format": a.rawCmd, "raw.scope": a.rawCmd,
		"raw.fold.toggle": a.rawFoldCmd, "raw.fold.close": a.rawFoldCmd, "raw.fold.open": a.rawFoldCmd,
		"raw.fold.all": a.rawFoldCmd, "raw.fold.none": a.rawFoldCmd,
		"nested.visual": a.visual, "palette.open": a.paletteOpen, "help.open": a.helpOpen,
		"help.close":    func(s core.State, c core.Command) (core.State, []core.Effect) { return closeModal(s, modalHelp), nil },
		"settings.open": a.settingsOpen, "property.edit": a.editProperty,
		"theme.cycle": a.themeCycle, "density.cycle": a.themeCycle, "app.close": a.quit,
		"app.quit": func(s core.State, c core.Command) (core.State, []core.Effect) {
			return s, []core.Effect{core.QuitEffect{}}
		},
		"document.next": a.documentStep, "document.prev": a.documentStep, "document.show": a.documentShow,
		"document.open": a.documentOpen, "buffer.open-document": a.documentOpen, "document.yank-source": a.documentYankSource,
		"markdown.toc.toggle": a.markdownCmd, "markdown.toc.next": a.markdownCmd, "markdown.toc.prev": a.markdownCmd,
		"markdown.heading.jump": a.markdownCmd, "markdown.link.next": a.markdownCmd, "markdown.link.prev": a.markdownCmd,
		"markdown.link.open": a.markdownCmd, "markdown.code.yank": a.markdownCmd, "value.expand": a.valueExpand,
		"documents.toggle": a.documentsToggle, "buffer.paste": a.bufferPaste, "viewer.paste": a.bufferPaste,
		"editor.key": a.editorKey, "prompt.key": a.promptKey, "prompt.accept": a.promptAccept, "prompt.cancel": a.promptCancel,
	} {
		h(id, f)
	}
	for _, id := range helpCmdIDs {
		e.HandleScope(modeHelp, id, a.wrap(a.helpCmd))
	}
	for _, id := range append([]string{"pick.insert", "pick.backspace", "pick.close", picker.CmdConfirm, picker.CmdModeCycle}, input.ReadlineCommandIDs()...) {
		e.HandleScope("pick", id, a.wrap(a.pickCmd))
	}
	for _, id := range append([]string{"files.insert", "files.backspace", "files.close", pathpicker.CmdOpen, pathpicker.CmdParent, pathpicker.CmdHiddenToggle, pathpicker.CmdSelectCurrent, pathpicker.CmdModeCycle}, input.ReadlineCommandIDs()...) {
		e.HandleScope("files", id, a.wrap(a.filesCmd))
	}
	a.catalog.installVerbs(e, func(s core.State) []core.ContextFrame {
		return ui.ContextChain(a.runtimeView(s), s.ActiveFrame().FocusID, nil)
	})
	return e
}

// shell builds the tea shell. Palette picks come back as commands; theme
// changes reach the renderer.
func (a *App) shell() *otea.Shell {
	s := a.sync(core.NewState(core.Frame{ID: pageID, FocusID: nodeTree, Mode: "normal"}))
	sh := otea.New(a.engine(), s, a.runtimeView, a.theme)
	sh.Renderer.Trail.Placement = a.trailPlacement
	sh.OnPassThrough = func(e core.PassToWidgetEffect) tea.Cmd {
		sh.State = a.pointer(sh.State, e)
		return nil
	}
	sh.OnCustom = func(e core.CustomEffect) tea.Cmd {
		if e.Kind == "catalog.changed" {
			sh.Engine.Keymap = a.km
			sh.Theme, sh.Renderer.Trail.Placement = a.theme, a.trailPlacement
		}
		switch d := e.Data.(type) {
		case core.Command:
			return func() tea.Msg { return core.CommandEvent{Command: d} }
		case ui.Theme:
			sh.Theme = d
		}
		return nil
	}
	return sh
}
