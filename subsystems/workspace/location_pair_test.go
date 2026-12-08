package workspace

import (
	"context"
	"testing"

	"ofam.dev/o-json/subsystems/structure"
	"ofam.dev/o-json/subsystems/values"
)

func TestLocationPairRejectsAmbiguousSelection(t *testing.T) {
	ref := values.Ref{Kind: "buffer", ID: "source"}
	tree, data := values.Ref{Kind: "region", ID: "tree"}, values.Ref{Kind: "region", ID: "data"}
	revision := values.NewRevision(ref, 1)
	root := values.NewValue(values.ValueInput{Kind: values.ArrayKind, Elements: []values.Value{{}, {}}})
	input := structure.StructureInput{Root: root, Revision: revision}
	frame := PaneFrame{
		Assignments: []PaneAssignment{{Pane: tree, Source: ref, Revision: revision}, {Pane: data, Source: ref, Revision: revision}},
		Focus:       data,
		Companion:   values.PairScope{Structure: tree, Data: data, Source: ref, Revision: revision},
		Change:      SourceChange{Index: structure.Index(input)},
	}
	path0, _ := values.ParsePath("$[0]")
	path1, _ := values.ParsePath("$[1]")
	first, second := values.NewLocation(ref, revision, path0), values.NewLocation(ref, revision, path1)
	identity := values.NewRowIdentity(values.RowInput{Locations: []values.Location{first, second}})
	event := values.SelectionEvent{Region: data, Identity: identity}
	peer := New(Dependencies{})
	published, err := peer.Dispatch(context.Background(), Input{Panes: &frame, Selection: &event})
	if err != nil || published.Pair().Match() != values.MatchAbsent {
		t.Fatalf("ambiguous row produced pair %v and error %v", published.Pair(), err)
	}
	event.Location = second
	published, err = peer.Dispatch(context.Background(), Input{Selection: &event})
	got, ok := published.Pair().Data()
	if err != nil || !ok || !got.Equal(second) {
		t.Fatalf("explicit contributor produced %v (%t), error %v", got, ok, err)
	}
}
