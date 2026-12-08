package main

import (
	"ofam.dev/ochazuke/core"
)

func (a *App) pointer(s core.State, effect core.PassToWidgetEffect) core.State {
	mouse := effect.Mouse
	if mouse == nil || mouse.Action != "press" || len(s.Modals) != 0 || a.prompt != nil {
		return s
	}
	id := effect.NodeID
	path, selected := a.pointerPath(s, id, mouse.X, mouse.Y)
	a.adoptFocus(s)
	if mouse.Button == "left" && selected {
		if id == nodeTree {
			a.revealStructure(a.cur(), a.curUI(), path)
			a.selectStructure(path)
		} else if id == a.focusID {
			a.selectData(path)
		}
	}
	a.w, a.h = s.Width, s.Height
	return a.sync(s)
}

func (a *App) pointerPath(s core.State, id string, x, y int) (Path, bool) {
	rect := s.Layout.Rects[id]
	x, y = x+rect.X, y+rect.Y
	row := itemAt(s, id, y)
	if id == nodeTree {
		rows := a.structRows(a.cur())
		if row >= 0 && row < len(rows) {
			return rows[row].s.Path, true
		}
		return nil, false
	}
	i := winIndex(id)
	if i < 0 || i >= len(a.wins) {
		return nil, false
	}
	w := a.wins[i]
	b := a.buf(w.buf)
	inner := s.Layout.InnerRects[id]
	switch w.view {
	case viewNested:
		return a.nestedPathAt(w, b, row)
	case viewPretty:
		return a.prettyScreenPathAt(w, b, y-inner.Y, inner.H)
	case viewTable:
		return a.tableCellPathAt(w, b, row, x-inner.X, inner.W)
	}
	return nil, false
}

func itemAt(s core.State, id string, y int) int {
	for _, item := range s.Layout.Items[id].Items {
		if y >= item.Rect.Y && y < item.Rect.Y+item.Rect.H {
			return item.Index
		}
	}
	return -1
}
