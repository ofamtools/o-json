package main

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"ofam.dev/o-json/subsystems/documents"
	"ofam.dev/ochazuke/core"
	"ofam.dev/ochazuke/widgets/pathpicker"
	"ofam.dev/ochazuke/widgets/picker"
	"path/filepath"
	"slices"
	"strings"
)

// --- edit, save, open ----------------------------------------------------------------------

func (a *App) editToggle(s core.State, c core.Command) (core.State, []core.Effect) {
	b := a.cur()
	b.Editable = !b.Editable
	if b.Editable {
		a.note("EDIT · raw view (4) edits the text · ctrl+s saves")
	} else {
		a.info("READ-ONLY · unsaved edits are kept")
	}
	return s, nil
}

// save is ctrl+s and W. ctrl+s writes the buffer where it came from (a
// folder and name are asked when it has none); W asks for a format first,
// then a folder and a file name.
func (a *App) save(s core.State, c core.Command) (core.State, []core.Effect) {
	b := a.cur()
	if c.ID == "file.saveas" {
		return a.formatPick(s)
	}
	a.saveFormat = ""
	if b.Path != "" {
		return a.write(s, core.Command{Args: map[string]any{"path": b.Path}})
	}
	return a.saveDir(s)
}

func (a *App) saveDir(s core.State) (core.State, []core.Effect) {
	b := a.cur()
	dir := a.cwd
	if b.Path != "" {
		dir = filepath.Dir(b.Path)
	}
	a.filesFor = "save"
	return a.openFiles(s, dir, pathpicker.PickDir)
}

// tableShown is the relation the active window shows for the current
// buffer, when it is a table.
func (a *App) tableShown() (Relation, Path, bool) {
	w := a.active()
	b := a.cur()
	if w.view != viewTable || w.buf != b.ID {
		return Relation{}, nil, false
	}
	rel, root := a.relation(w, b)
	return rel, root, true
}

// formatPick offers every save format; the pick goes on to the folder.
func (a *App) formatPick(s core.State) (core.State, []core.Effect) {
	rows := "the rows of the result (1 shows the focused table)"
	rel, root, table := a.tableShown()
	if table {
		rows = fmt.Sprintf("the table as shown: %s, %d rows × %d columns", root.String(), len(rel.Rows), len(rel.Columns))
	}
	subs := map[string]string{
		"pretty":   "indented JSON (.json)",
		"minified": "one-line JSON (.json)",
		"jsonl":    "one JSON value per line (.jsonl)",
		"csv":      "comma-separated, " + rows,
		"tsv":      "tab-separated, " + rows,
		"yaml":     "YAML document (.yaml)",
		"toml":     "TOML document (.toml)",
		"md":       "Markdown table or timeline (.md)",
	}
	var items []picker.Item
	for _, f := range SaveFormats {
		items = append(items, picker.Item{ID: f, Title: f, Subtitle: subs[f]})
	}
	m := picker.New("Save as", items)
	m.Scope = "pick"
	if table {
		m.SelectedIdx = max(slices.Index(SaveFormats, "csv"), 0)
	}
	return openModal(s, modalPick, "pick", &pickModal{kind: "format", m: m}), nil
}

// formatExt is the file extension a save format writes.
func formatExt(format string) string {
	switch format {
	case "jsonl", "csv", "tsv", "yaml", "toml", "md":
		return "." + format
	}
	return ".json"
}

// write saves the current buffer to path. The format is the "format" arg
// (W's pick), else what the extension implies. CSV and TSV from a table
// view write exactly the table on screen; everything else goes through
// Buffer.Save (the text as typed, or the pipeline's result).
func (a *App) write(s core.State, c core.Command) (core.State, []core.Effect) {
	b := a.cur()
	path, format := c.Arg("path"), c.Arg("format")
	a.saveFormat = ""
	if path == "" {
		path = b.Path
	}
	if path == "" {
		return a.saveDir(s)
	}
	if !b.Editable && b.Path != "" && samePath(path, b.Path) {
		a.warn("READ-ONLY: ctrl+e enables saving over " + b.Name + " · W saves a copy")
		return s, nil
	}
	if format == "" {
		format = FormatForPath(path)
	}
	var err error
	what := ""
	if rel, root, ok := a.tableShown(); ok && (format == "csv" || format == "tsv") {
		err = b.ExportRelation(path, format, rel)
		what = fmt.Sprintf(" · the table at %s, %d rows", root.String(), len(rel.Rows))
	} else if format == "md" && a.active().view == viewReader && a.reader != nil {
		entries := a.readerEntries(b)
		var buf bytes.Buffer
		err = ExportMarkdownTimeline(&buf, entries, &a.reader.Timeline)
		if err == nil {
			err = atomicWrite(path, buf.Bytes())
		}
		what = fmt.Sprintf(" · %s timeline, %d items", a.reader.Name, len(entries))
	} else {
		err = b.Save(path, format)
	}
	if errors.Is(err, ErrNoPath) {
		a.warn(err.Error())
		return a.saveDir(s)
	}
	if err != nil {
		a.fail("not saved: " + err.Error())
		return s, nil
	}
	if ext := strings.ToLower(filepath.Ext(path)); b.Path == "" && (ext == ".json" || ext == ".jsonl") {
		b.Path, b.Name, b.Dirty = path, filepath.Base(path), false
	}
	a.note("saved " + path + what)
	return s, nil
}

func (a *App) openFiles(s core.State, dir string, mode pathpicker.PickMode) (core.State, []core.Effect) {
	m, err := pathpicker.New(a.fs, dir, mode)
	if err != nil && dir != a.cwd {
		m, err = pathpicker.New(a.fs, a.cwd, mode)
	}
	if err != nil {
		a.fail("cannot browse " + dir + ": " + err.Error())
		return s, nil
	}
	m.MatchMode = picker.MatchMode(a.match)
	return openModal(s, modalFiles, "files", m), nil
}

func (a *App) filesOpen(s core.State, c core.Command) (core.State, []core.Effect) {
	dir := a.cwd
	if p := a.cur().Path; p != "" {
		dir = filepath.Dir(p)
	}
	a.filesFor = "open"
	return a.openFiles(s, dir, pathpicker.PickFile)
}

func (a *App) filesCmd(s core.State, c core.Command) (core.State, []core.Effect) {
	m, ok := modalData(s, modalFiles).(*pathpicker.Model)
	if !ok {
		return s, nil
	}
	var picked *pathpicker.DirEntry
	switch c.ID {
	case "files.insert":
		m.AppendQuery(c.Arg("text"))
	case "files.backspace":
		if m.Query == "" {
			m.Parent()
		} else {
			m.BackspaceQuery()
		}
	case "files.close":
		return closeModal(s, modalFiles), nil
	default:
		m.List().PageSize = max(a.h*80/100-6, 1)
		picked, _ = m.HandleCommand(c)
	}
	if m.Err != "" {
		a.fail(m.Err)
	}
	if picked == nil {
		return s, nil
	}
	s = closeModal(s, modalFiles)
	if a.filesFor == "open" {
		return a.load(s, core.Command{Args: map[string]any{"path": picked.Path}})
	}
	b := a.cur()
	stem := "untitled"
	if b.Path != "" {
		stem = strings.TrimSuffix(filepath.Base(b.Path), filepath.Ext(b.Path)) + ".copy"
	}
	ext, label := formatExt(a.saveFormat), "save as "+a.saveFormat
	switch {
	case a.saveFormat == "" && a.active().view == viewTable:
		ext, label = ".csv", "save as (.json .jsonl .csv .tsv)"
	case a.saveFormat == "":
		label = "save as (.json .jsonl .csv .tsv)"
	}
	a.openPrompt("saveas", label, filepath.Join(picked.Path, stem+ext), nil, "")
	return s, nil
}

// load opens path into a new read-only buffer.
func (a *App) load(s core.State, c core.Command) (core.State, []core.Effect) {
	path := c.Arg("path")
	if path == "" {
		return a.filesOpen(s, c)
	}
	raw, err := documents.ReadSource(context.Background(), path, nil)
	if err != nil {
		a.fail("cannot open " + path + ": " + err.Error())
		return s, nil
	}
	nb, err := NewBuffer(path, raw, false)
	if nb == nil {
		a.fail(fmt.Sprintf("cannot open %s: %v", path, err))
		return s, nil
	}
	a.adoptDocs(nb)
	a.ring.Add(nb)
	a.attach(nb)
	if w := a.active(); w.view == viewRaw {
		w.view = viewNested
	}
	a.focusID = nodeTree
	a.openFocus()
	a.note("opened " + nb.Name + " READ-ONLY · ctrl+e edits · ctrl+6 goes back")
	return s, nil
}
