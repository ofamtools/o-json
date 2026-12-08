package documents

import "ofam.dev/o-json/subsystems/values"

const maxUndo = 100

type historyEntry struct {
	state  WorkingState
	change *values.Change
}

func (e historyEntry) State() WorkingState    { return e.state }
func (e historyEntry) Change() *values.Change { return e.change }

// History records coherent working states for one editable source.
type History struct {
	past   []historyEntry
	future []historyEntry
}

func (h *History) CanUndo() bool { return len(h.past) != 0 }
func (h *History) CanRedo() bool { return len(h.future) != 0 }

func (h *History) Push(state WorkingState, change *values.Change) {
	h.past = append(h.past, historyEntry{state: state, change: change})
	if len(h.past) > maxUndo {
		h.past[0] = historyEntry{}
		h.past = h.past[1:]
	}
	h.future = nil
}

func (h *History) Undo(current WorkingState) (WorkingState, *values.Change, bool) {
	return h.step(current, &h.past, &h.future)
}

func (h *History) Redo(current WorkingState) (WorkingState, *values.Change, bool) {
	return h.step(current, &h.future, &h.past)
}

func (h *History) step(current WorkingState, from, to *[]historyEntry) (WorkingState, *values.Change, bool) {
	n := len(*from)
	if n == 0 {
		return current, nil, false
	}
	entry := (*from)[n-1]
	(*from)[n-1] = historyEntry{}
	*from = (*from)[:n-1]
	change := entry.Change()
	*to = append(*to, historyEntry{state: current, change: change})
	return entry.State(), change, true
}

func (h *History) clearRedo() { h.future = nil }

func (h *History) Past() []WorkingState   { return historyStates(h.past) }
func (h *History) Future() []WorkingState { return historyStates(h.future) }

func historyStates(entries []historyEntry) []WorkingState {
	out := make([]WorkingState, len(entries))
	for i, entry := range entries {
		out[i] = entry.State()
	}
	return out
}
