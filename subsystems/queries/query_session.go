package queries

import (
	"context"
	"sync"

	"ofam.dev/o-json/subsystems/values"
)

type QuerySession struct {
	mu    sync.Mutex
	slots map[values.QuerySlot]*RunSlot
}

func NewQuerySession() *QuerySession {
	return &QuerySession{slots: make(map[values.QuerySlot]*RunSlot)}
}

func (s *QuerySession) slot(key values.QuerySlot, create bool) *RunSlot {
	s.mu.Lock()
	defer s.mu.Unlock()
	slot := s.slots[key]
	if slot == nil && create {
		slot = NewRunSlot(key)
		s.slots[key] = slot
	}
	return slot
}

func (s *QuerySession) Begin(ctx context.Context, input values.QueryInput) (values.RunToken, context.Context, bool) {
	return s.slot(input.Slot, true).Begin(ctx, input)
}

func (s *QuerySession) Accept(result values.QueryResult) bool {
	token := result.Token()
	slot := s.slot(token.Slot(), false)
	return slot != nil && slot.Accept(result)
}

func (s *QuerySession) Cancel(key values.QuerySlot) bool {
	slot := s.slot(key, false)
	return slot != nil && slot.Cancel()
}
