package main

import (
	"context"
	"fmt"
	"path/filepath"
	"sort"
	"strings"

	"ofam.dev/ochazuke/core"
)

// The document noun's verbs. Existing verbs compose with them rather than
// being repeated: yank.value and yank.path copy a selected document's value
// and path (selecting moves the focus there), file.saveas exports the
// documents, pane.focus {pane: documents} focuses the pane, and
// buffer.next/prev/pick reach the buffers document.open makes.

// selectDoc selects document i of src. documents.scope all moves the focus
// to its path (Structure follows) and switches the data view by kind
// (documents.views); buffer opens it as its own buffer.
func (a *App) selectDoc(src *Buffer, i int) {
	if i < 0 || i >= len(src.Docs) {
		return
	}
	a.docs.sel[src.ID] = i
	for p := src.Docs[i].Parent; p >= 0; p = src.Docs[p].Parent {
		delete(a.docs.closed[src.ID], p)
	}
	if a.docs.set.scope == "buffer" {
		a.openDoc(src, i)
		return
	}
	if a.cur().ID != src.ID && a.ring.Switch(src.ID) {
		a.attach(src)
	}
	p := docPath(src, i)
	a.bufUI(src).focus = p
	a.docView(src.Docs[i].Kind)
	a.info(fmt.Sprintf("document %d of %d · %s · %s", i+1, len(src.Docs), src.Docs[i].Kind, p.String()))
}

// docView switches the active window to the view documents.views names for
// kind; kinds it does not name keep the current view.
func (a *App) docView(kind string) {
	v, ok := a.docs.set.views[kind]
	if !ok || v <= 0 || v >= len(viewNames) {
		return
	}
	if w := a.active(); w.view != v {
		w.view, w.ed, w.seen, w.anchor = v, nil, "", -1
	}
}

// docArg is the document a command names ({document} or {index}), else the
// selected one.
func (a *App) docArg(src *Buffer, c core.Command, name string) (int, bool) {
	i, ok := intArg(c.Args[name])
	if !ok {
		i = a.docs.sel[src.ID]
	}
	if i < 0 || i >= len(src.Docs) {
		a.info("no such document")
		return 0, false
	}
	return i, true
}

// documentShow (document.show {index}) selects a document.
func (a *App) documentShow(s core.State, c core.Command) (core.State, []core.Effect) {
	src := a.docSource()
	if i, ok := a.docArg(src, c, "index"); ok {
		a.selectDoc(src, i)
	}
	return s, nil
}

// documentStep (document.next, document.prev) selects the next or previous
// document in pre-order, from any pane; a count moves that many.
func (a *App) documentStep(s core.State, c core.Command) (core.State, []core.Effect) {
	src := a.docSource()
	var order []int
	for i, d := range src.Docs {
		if d.Parent < 0 || a.docs.set.tree {
			order = append(order, i)
		}
	}
	if len(order) == 0 {
		a.info("no documents")
		return s, nil
	}
	sel := a.docs.sel[src.ID]
	at := sort.SearchInts(order, sel) // the first at or after sel
	n := c.Times()
	if c.ID == "document.prev" {
		n = -n
	} else if at == len(order) || order[at] != sel {
		at-- // sel is not listed (a nested document with documents.tree off)
	}
	to := min(max(at+n, 0), len(order)-1)
	if order[to] == sel {
		word := "next"
		if n < 0 {
			word = "previous"
		}
		a.info("no " + word + " document")
		return s, nil
	}
	a.selectDoc(src, order[to])
	return s, nil
}

// documentOpen (document.open {document}, buffer.open-document) opens a
// document as a new buffer and focuses the data window. Without an argument,
// outside the Documents pane, a JSON or Markdown string under the cursor
// opens; else the selected document does.
func (a *App) documentOpen(s core.State, c core.Command) (core.State, []core.Effect) {
	src := a.docSource()
	if _, given := c.Args["document"]; !given && a.focusScope() != scopeDocs && a.openFocusedString() {
		return a.paneFocus(s, core.Command{Args: map[string]any{"pane": "data"}})
	}
	i, ok := a.docArg(src, c, "document")
	if !ok {
		return s, nil
	}
	a.docs.sel[src.ID] = i
	a.openDoc(src, i)
	return a.paneFocus(s, core.Command{Args: map[string]any{"pane": "data"}})
}

// openFocusedString opens the focused value as a buffer when it is a string
// holding JSON or Markdown.
func (a *App) openFocusedString() bool {
	b := a.cur()
	p := a.bufUI(b).focus
	v, _ := AtPath(a.display(b), p)
	str, ok := v.(string)
	if !ok {
		return false
	}
	kind, val := DetectEmbedded(str, a.docs.set.nested)
	if kind == EmbeddedNone {
		return false
	}
	text := str
	if val != nil {
		if out, err := FormatJSON(val, true); err == nil {
			text = string(out)
		}
	}
	a.newDocBuffer(text, bufName(b)+" › "+p.String(), kind)
	return true
}

// openDoc switches to the buffer opened from document i of src, opening it
// first when there is none.
func (a *App) openDoc(src *Buffer, i int) {
	ref := docRef{src.ID, i}
	if id, ok := a.docs.opened[ref]; ok && a.ring.Switch(id) {
		a.attach(a.cur())
		a.docView(src.Docs[i].Kind)
		a.info("document " + bufName(a.cur()))
		return
	}
	d := src.Docs[i]
	text, _ := d.Value.(string)
	if d.Kind != DocMarkdown {
		out, err := FormatJSON(d.Value, true)
		if err != nil {
			a.fail(err.Error())
			return
		}
		text = string(out)
	}
	where := docPath(src, i).String()
	if d.Parent < 0 {
		where = fmt.Sprintf("L%d [%d:%d]", d.Line, d.Start, d.End)
	}
	nb := a.newDocBuffer(text, bufName(src)+" › "+where, d.Kind)
	a.docs.from[nb.ID], a.docs.opened[ref] = ref, nb.ID
}

// newDocBuffer adds an editable buffer over text and shows it in the active
// window, in the view documents.views names for kind (Markdown otherwise
// shows its text in the raw view).
func (a *App) newDocBuffer(text, name, kind string) *Buffer {
	nb, _ := NewBuffer("", text, true)
	nb.Name = name
	a.adoptDocs(nb)
	a.ring.Add(nb)
	a.attach(nb)
	w := a.active()
	if _, arr := nb.Value.([]any); arr {
		w.view = viewTable
	} else if w.view == viewRaw || w.view == viewReader {
		w.view = viewNested
	}
	if kind == DocMarkdown {
		w.view = viewRaw
	}
	a.docView(kind)
	a.note("opened " + name + " as buffer " + fmt.Sprint(a.bufPos(nb)) + " · ctrl+6 goes back")
	return nb
}

// docSourceText is a document's original text: its span in the buffer text
// for a top-level document, in the containing string for a nested one.
func docSourceText(b *Buffer, i int) (string, bool) {
	d := b.Docs[i]
	text := b.RawText
	if d.Parent >= 0 {
		parent := b.Docs[d.Parent]
		if d.Path == "" {
			text, _ = parent.Value.(string)
		} else if p, err := ParsePath(d.Path); err == nil {
			v, _ := AtPath(parent.Value, p)
			text, _ = v.(string)
			if d.Kind == DocJSON {
				text = strings.TrimSpace(text)
			}
		}
	}
	if d.Start < 0 || d.End > len(text) || d.Start > d.End {
		return "", false
	}
	return text[d.Start:d.End], true
}

// documentYankSource (document.yank-source {document}) copies a document's
// original text, not re-encoded.
func (a *App) documentYankSource(s core.State, c core.Command) (core.State, []core.Effect) {
	src := a.docSource()
	i, ok := a.docArg(src, c, "document")
	if !ok {
		return s, nil
	}
	text, ok := docSourceText(src, i)
	if !ok {
		a.fail("the document's text is not available")
		return s, nil
	}
	return s, a.yankText(text, fmt.Sprintf("source of document %d", i+1))
}

// yankText puts text in the register and copies it to the clipboard.
func (a *App) yankText(text, what string) []core.Effect {
	a.register = text
	if a.copy == nil {
		a.info("yanked the " + what + " to the register (no clipboard tool): " + clipText(singleLine(text), 60))
		return nil
	}
	a.info("yanked the " + what + ": " + clipText(singleLine(text), 60))
	cp := a.copy
	return []core.Effect{core.AsyncEffect{Slot: "clipboard", Command: "clipboard.done", Run: func(context.Context) (any, error) { return nil, cp(text) }}}
}

// documentsToggle (documents.toggle) shows or hides the pane for the session;
// the documents.pane setting stays the default.
func (a *App) documentsToggle(s core.State, c core.Command) (core.State, []core.Effect) {
	on := !a.docsShown()
	a.docs.toggled = &on
	if on {
		a.focusID = nodeDocs
		a.info("Documents pane shown")
	} else {
		a.info("Documents pane hidden · documents.toggle shows it again")
	}
	return s, nil
}

// bufferPaste (buffer.paste, alias viewer.paste) opens the clipboard text as
// a new buffer, read like a file: documents found in it are listed.
func (a *App) bufferPaste(s core.State, c core.Command) (core.State, []core.Effect) {
	text, err := readClipboard()
	if err != nil {
		a.fail(err.Error())
		return s, nil
	}
	if strings.TrimSpace(text) == "" {
		a.info("the clipboard is empty")
		return s, nil
	}
	nb, _ := NewBuffer("", text, true)
	nb.Name = "[clipboard]"
	a.adoptDocs(nb)
	a.ring.Add(nb)
	a.attach(nb)
	w := a.active()
	if _, arr := nb.Value.([]any); arr {
		w.view = viewTable
	} else if w.view == viewRaw {
		w.view = viewNested
	}
	a.focusID = nodeTree
	a.openFocus()
	msg := fmt.Sprintf("pasted %d bytes as buffer %d", len(text), a.bufPos(nb))
	if nb.ParseErr != nil {
		a.warn(msg + " · " + nb.Status())
	} else {
		a.note(msg + " · " + plural(topDocs(nb.Docs), "document"))
	}
	return s, nil
}

// saveExtracted saves a buffer whose documents were found in text to the
// file it was read from, as documents.save says: new refuses (the caller
// asks for a new path, so the original text is never replaced by JSON);
// splice writes each document's current value back into its span.
func (b *Buffer) saveExtracted(path string) error {
	if b.DocSave != "splice" {
		return fmt.Errorf("%w: %s holds text around its JSON; documents.save is new, so it saves as a new JSON file", ErrNoPath, filepath.Base(path))
	}
	v, err := b.Preview()
	if err != nil {
		return err
	}
	var tops []Document
	for _, d := range b.Docs {
		if d.Parent < 0 {
			tops = append(tops, d)
		}
	}
	vals := []any{v}
	if len(tops) > 1 {
		arr, ok := v.([]any)
		if !ok || len(arr) != len(tops) {
			return fmt.Errorf("splice needs one value per document (%d); the pipeline changed their number: save as a new file with W", len(tops))
		}
		vals = arr
	}
	text := b.RawText
	for k := len(tops) - 1; k >= 0; k-- {
		d := tops[k]
		if d.Start < 0 || d.End > len(text) || d.Start > d.End {
			return fmt.Errorf("document %d: its span is out of the text", d.Index+1)
		}
		out, err := FormatJSON(vals[k], strings.Contains(text[d.Start:d.End], "\n"))
		if err != nil {
			return err
		}
		text = text[:d.Start] + strings.TrimRight(string(out), "\n") + text[d.End:]
	}
	if err := atomicWrite(path, []byte(text)); err != nil {
		return err
	}
	b.Path, b.origin, b.Name, b.saved = path, path, filepath.Base(path), text
	b.BreakUndo()
	b.SetRaw(text) // one undo step back to the text and pipeline before the save
	b.Pipeline = nil
	b.BreakUndo()
	b.Dirty = false
	return nil
}
