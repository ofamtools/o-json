package queries

import (
	"context"
	"testing"

	"ofam.dev/o-json/subsystems/values"
)

func TestRunSlotOwnership(t *testing.T) {
	ctx := context.Background()
	slot := values.QuerySlot{Pane: values.Ref{Kind: "pane", ID: "left"}}
	revision := values.NewRevision(values.Ref{Kind: "document", ID: "sample"}, 1)
	s := NewQuerySession()
	first := values.QueryInput{Slot: slot, Revision: revision, Generation: 1}
	firstToken, firstContext, started := s.Begin(ctx, first)
	if !started {
		t.Fatal("first generation was rejected")
	}

	next := values.QueryInput{Slot: slot, Revision: revision.Next(), Generation: 2}
	nextToken, nextContext, started := s.Begin(ctx, next)
	if !started || firstContext.Err() != context.Canceled || nextContext.Err() != nil {
		t.Fatalf("supersede old=%v next=%v started=%v", firstContext.Err(), nextContext.Err(), started)
	}
	if _, _, started := s.Begin(ctx, first); started {
		t.Fatal("an out-of-order older generation started")
	}
	wrongRevision := values.NewRunToken(values.QueryInput{Slot: slot, Revision: revision, Generation: 2})
	for _, stale := range []values.RunToken{firstToken, wrongRevision} {
		if s.Accept(values.NewQueryResult(values.QueryOutcome{Token: stale})) {
			t.Fatal("accepted stale query")
		}
	}
	result := values.NewQueryResult(values.QueryOutcome{Token: nextToken, Values: []values.Value{{}}})
	if !s.Accept(result) || s.Accept(result) {
		t.Fatal("completion should claim current ownership exactly once")
	}
	null, ok := result.Values().At(0)
	if result.Empty() || !ok || null.Kind() != values.NullKind {
		t.Fatal("single null was confused with no outputs")
	}

	input := values.QueryInput{Slot: slot, Revision: revision.Next(), Generation: 3}
	token, runContext, _ := s.Begin(ctx, input)
	if !s.Cancel(slot) || s.Cancel(slot) || runContext.Err() != context.Canceled {
		t.Fatal("cancel should release ownership and stop its context")
	}
	if s.Accept(values.NewQueryResult(values.QueryOutcome{Token: token})) {
		t.Fatal("accepted cancelled query")
	}
}
