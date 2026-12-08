package main

import (
	"fmt"
	"ofam.dev/ochazuke/core"
	"ofam.dev/ochazuke/widgets/picker"
	"slices"
	"strconv"
)

// --- buffers and windows ----------------------------------------------------------------

// attach shows the ring's current buffer b in the active window.
func (a *App) attach(b *Buffer) {
	w := a.active()
	w.buf, w.ed, w.seen, w.anchor = b.ID, nil, "", -1
	a.bufUI(b)
}

func (a *App) bufferCmd(s core.State, c core.Command) (core.State, []core.Effect) {
	ok := true
	switch c.ID {
	case "buffer.new":
		nb := NewScratch()
		a.ring.Add(nb)
		a.attach(nb)
		a.startScratch(nb)
		a.note("new scratch buffer · type JSON · ctrl+s asks for a path")
		return s, nil
	case "buffer.next":
		ok = a.ring.Cycle(c.Times())
	case "buffer.prev":
		ok = a.ring.Cycle(-c.Times())
	case "buffer.alt":
		ok = a.ring.Alternate()
	case "buffer.switch":
		id, _ := strconv.Atoi(fmt.Sprint(c.Args["id"]))
		ok = a.ring.Switch(id)
	}
	if !ok {
		a.info("no other buffer")
		return s, nil
	}
	a.attach(a.cur())
	a.info(fmt.Sprintf("buffer %d of %d · %s", a.bufPos(a.cur()), len(a.ring.List()), bufName(a.cur())))
	return s, nil
}

func (a *App) bufferPick(s core.State, c core.Command) (core.State, []core.Effect) {
	var items []picker.Item
	for _, b := range a.ring.List() {
		flags := ""
		if b.Dirty {
			flags += " [+]"
		}
		if !b.Editable {
			flags += " read-only"
		}
		items = append(items, picker.Item{ID: strconv.Itoa(b.ID), Title: fmt.Sprintf("%d %s%s", b.ID, bufName(b), flags), Subtitle: b.Path})
	}
	m := picker.New("Buffers", items)
	m.Scope = "pick"
	return openModal(s, modalPick, "pick", &pickModal{kind: "buffers", m: m}), nil
}

func (a *App) windowCmd(s core.State, c core.Command) (core.State, []core.Effect) {
	switch c.ID {
	case "window.split":
		if len(a.wins) > 1 {
			a.info("already split · ctrl+w w switches · ctrl+w q closes")
			return s, nil
		}
		w := a.active()
		nw := newWindow(w.buf, viewTable)
		if w.view == viewTable {
			nw.view = viewNested
		}
		if list := a.ring.List(); len(list) > 1 {
			i := slices.IndexFunc(list, func(b *Buffer) bool { return b.ID == w.buf })
			nw.buf, nw.view = list[(i+1)%len(list)].ID, w.view
		}
		a.wins = append(a.wins, nw)
		a.setFocus(winNode(1))
	case "window.next":
		a.setFocus(winNode((a.win + 1) % len(a.wins)))
	case "window.close", "window.only":
		if len(a.wins) == 1 {
			a.info("only one window")
			return s, nil
		}
		keep := a.wins[a.win]
		if c.ID == "window.close" {
			keep = a.wins[1-a.win]
		}
		a.wins, a.win = []*window{keep}, 0
	}
	a.ring.Switch(a.active().buf)
	return s, nil
}
