package values_test

import (
	"testing"

	"ofam.dev/o-json/subsystems/values"
)

func TestProjectionIsImmutable(t *testing.T) {
	ref := values.Ref{Kind: "document", ID: "orders"}
	revision := values.NewRevision(ref, 7)
	root := values.NewLocation(ref, revision, values.Path{})
	input := []values.Location{root}
	identity := values.NewRowIdentity(values.RowInput{Locations: input, Discriminator: "row"})
	input[0] = values.Location{}
	columns := []values.Column{
		values.NewColumn(values.ColumnInput{Name: "z"}),
		values.NewColumn(values.ColumnInput{Name: "a"}),
	}
	cells := []values.Cell{values.NewCell(values.CellInput{Present: true, Identity: identity}), {}}
	rows := []values.RelationRow{values.NewRelationRow(values.RelationRowInput{Identity: identity, Cells: cells})}
	relation := values.NewRelation(values.RelationData{Columns: columns, Rows: rows})
	rows[0], columns[0], cells[0] = values.RelationRow{}, values.Column{}, values.Cell{}
	assertRelation(t, relation, root)

	matches := []values.Match{values.NewMatch(values.Value{}, root)}
	matchSet := values.NewMatchSet(matches)
	matches[0] = values.Match{}
	if got, ok := matchSet.At(0); !ok || !got.Location().Equal(root) {
		t.Fatal("changing input matches altered the match set")
	}
}

func assertRelation(t *testing.T, relation values.Relation, root values.Location) {
	t.Helper()
	first, _ := relation.Columns().At(0)
	second, _ := relation.Columns().At(1)
	row, _ := relation.Rows().At(0)
	location, _ := row.Identity().Locations().At(0)
	if first.Name() != "z" || second.Name() != "a" || !location.Equal(root) {
		t.Fatal("changing input changed a published column or row identity")
	}
	null, _ := row.Cells().At(0)
	padding, _ := row.Cells().At(1)
	if value, present := null.Value(); !present || value.Kind() != values.NullKind || !null.Identity().HasSource() {
		t.Fatal("present null lost its presence or source")
	}
	if _, present := padding.Value(); present {
		t.Fatal("missing padding became a present value")
	}
}

func TestPairPresenceAndRevision(t *testing.T) {
	ref := values.Ref{Kind: "document", ID: "one"}
	revision := values.NewRevision(ref, 0)
	location := values.NewLocation(ref, revision, values.Path{})
	pair := values.NewPairSelection(values.PairData{
		HasSchema: true, Data: location, HasData: true, Match: values.MatchExact,
	})
	if path, ok := pair.Schema(); !ok || !path.IsRoot() || pair.Match() != values.MatchExact {
		t.Fatal("valid root schema location lost its presence")
	}
	if data, ok := pair.Data(); !ok || !data.Equal(location) {
		t.Fatal("valid root data location lost its presence")
	}
	if _, ok := (values.PairSelection{}).Schema(); ok {
		t.Fatal("zero pair must report absent schema")
	}
	if _, ok := (values.PairSelection{}).Data(); ok {
		t.Fatal("zero pair must report absent data")
	}
	if revision.Equal(revision.Next()) || revision.Equal(values.NewRevision(values.Ref{ID: "two"}, 0)) {
		t.Fatal("revision equality ignored generation or source")
	}
	if values.NewRowIdentity(values.RowInput{Discriminator: "heading"}).HasSource() {
		t.Fatal("synthetic heading must have no source")
	}
}

func TestPathMapIsImmutable(t *testing.T) {
	source, target := pathOf(t, "orders[1]"), pathOf(t, "orders[0]")
	input := []values.PathMapping{{From: source, To: target}}
	change := values.NewChange(values.ChangeInput{Remap: values.NewPathMap(input)})
	input[0] = values.PathMapping{}
	if mapped, ok := change.Remap(source); !ok || !mapped.Equal(target) {
		t.Fatal("explicit map changed with its input")
	}
	if _, ok := change.Remap(source.Child(values.NewSegment(values.SegmentInput{Key: "sku"}))); ok {
		t.Fatal("an unproven descendant was remapped")
	}
}

func TestInverseRemapRequiresUniqueProvenDestination(t *testing.T) {
	first, second := pathOf(t, "orders[1]"), pathOf(t, "orders[2]")
	destination, overwritten := pathOf(t, "moved"), pathOf(t, "overwritten")
	paths := values.NewPathMap([]values.PathMapping{
		{From: first, To: overwritten},
		{From: first, To: destination},
		{From: first, To: destination},
		{From: second, To: destination},
		{From: pathOf(t, "rooted"), To: values.Path{}},
	})
	change := values.NewChange(values.ChangeInput{Remap: paths})
	for _, path := range []values.Path{destination, overwritten, pathOf(t, "unrelated")} {
		if got, ok := change.InverseRemap(path); ok {
			t.Errorf("unexpected inverse of %s: %s", path, got)
		}
	}
	if got, ok := change.InverseRemap(values.Path{}); !ok || got.String() != "rooted" {
		t.Fatal("unique source of root was lost")
	}
}
