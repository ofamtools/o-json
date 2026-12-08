package queries

import (
	"context"
	"sync"

	"ofam.dev/o-json/subsystems/values"
)

// RunSlot serializes transport ownership for one named effect.
type RunSlot struct {
	mu         sync.Mutex
	key        values.QuerySlot
	generation uint64
	token      values.RunToken
	ctx        context.Context
	cancel     context.CancelFunc
}

func NewRunSlot(slot values.QuerySlot) *RunSlot { return &RunSlot{key: slot} }

func (s *RunSlot) Begin(ctx context.Context, input values.QueryInput) (values.RunToken, context.Context, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if ctx.Err() != nil || (input.Generation != 0 && input.Generation <= s.generation) {
		return values.RunToken{}, ctx, false
	}
	s.invalidate()
	if input.Generation == 0 {
		input.Generation = s.generation + 1
	}
	input.Slot = s.key
	s.generation = input.Generation
	s.token = values.NewRunToken(input)
	s.ctx, s.cancel = context.WithCancel(ctx)
	return s.token, s.ctx, true
}

func (s *RunSlot) Accept(result values.QueryResult) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.cancel == nil || !s.token.Equal(result.Token()) {
		return false
	}
	live := s.ctx.Err() == nil
	s.invalidate()
	return live
}

func (s *RunSlot) Cancel() bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.invalidate()
}

func (s *RunSlot) Idle() bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.cancel == nil
}

// invalidate releases ownership before signalling cancellation.
func (s *RunSlot) invalidate() bool {
	cancel := s.cancel
	s.cancel, s.ctx = nil, nil
	s.token = values.RunToken{}
	if cancel == nil {
		return false
	}
	cancel()
	return true
}
