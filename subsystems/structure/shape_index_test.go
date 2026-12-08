package structure_test

import (
	"slices"
	"testing"

	"ofam.dev/o-json/subsystems/structure"
	"ofam.dev/o-json/subsystems/values"
)

func TestResolveUsesContinuityAndSourceOrder(t *testing.T) {
	rev := revision()
	index := structure.Index(structure.StructureInput{Root: ordersDocument(), Revision: rev})
	pattern := pathOf(t, "orders[].items[].sku")
	for _, tc := range []struct {
		preferred string
		revision  values.Revision
		want      string
	}{
		{"orders[2].items[1].sku", rev, "orders[2].items[1].sku"},
		{"orders[2].items[0].other", rev, "orders[2].items[0].sku"},
		{"orders[2].items", rev, "orders[2].items[0].sku"},
		{"orders[2].items[1].sku", rev.Next(), "orders[0].items[1].sku"},
		{"orders[2].items[1].sku", values.NewRevision(values.Ref{ID: "another"}, rev.Generation()), "orders[0].items[1].sku"},
		{"orders[1].items", rev, "orders[0].items[1].sku"},
	} {
		preferred := values.NewLocation(tc.revision.Ref(), tc.revision, pathOf(t, tc.preferred))
		got, kind := index.Resolve(pattern, preferred)
		if kind != values.MatchExact || got.Path().String() != tc.want {
			t.Errorf("%s at %v: resolve = %s (%v), want %s (exact)", tc.preferred, tc.revision, got.Path(), kind, tc.want)
		}
	}
}

func TestShapeFallbackDistinguishesRootAndAbsence(t *testing.T) {
	rev := revision()
	index := structure.Index(structure.StructureInput{Root: ordersDocument(), Revision: rev})
	for _, tc := range []struct {
		pattern string
		want    string
		kind    values.MatchKind
	}{
		{"orders[].items[1].sku.missing", "orders[0].items[1].sku", values.MatchAncestor},
		{"orders[1].items[].sku", "orders[1].items", values.MatchAncestor},
		{"nothing.here", "$", values.MatchAncestor},
		{"$", "$", values.MatchExact},
	} {
		location, kind := index.Resolve(pathOf(t, tc.pattern), values.Location{})
		if kind != tc.kind || location.Path().String() != tc.want || !location.Revision().Equal(rev) {
			t.Errorf("%s: resolve = %s (%v), want %s (%v)", tc.pattern, location.Path(), kind, tc.want, tc.kind)
		}
	}
	if _, kind := (structure.ShapeIndex{}).Resolve(values.Path{}, values.Location{}); kind != values.MatchAbsent {
		t.Fatal("an uninitialized index reported an existing root")
	}
	pattern, kind := index.SchemaPath(pathOf(t, "orders[2].items[1].sku"))
	if kind != values.MatchExact || pattern.String() != "orders[].items[].sku" {
		t.Fatalf("concrete null normalized to %s (%v)", pattern, kind)
	}
	pattern, kind = index.SchemaPath(pathOf(t, "orders[2].items[0].missing"))
	if kind != values.MatchAncestor || pattern.String() != "orders[].items[]" {
		t.Fatalf("missing field normalized to %s (%v)", pattern, kind)
	}
}

func TestShapeIndexPreservesBaselineStatisticsAndOrder(t *testing.T) {
	root := array(
		object(field("z", scalar("first")), field("a", values.Value{}), field("", array())),
		object(field("a", scalar("later")), field("[]", scalar("literal"))),
		values.Value{},
	)
	index := structure.New().Index(structure.StructureInput{Root: root})
	want := []string{"$", "$[]", "$[].z", "$[].a", `$[][""]`, `$[][""][]`, `$[]["[]"]`}
	if got := rowPaths(index.Rows()); !slices.Equal(got, want) {
		t.Fatalf("schema order = %v, want %v", got, want)
	}
	row, _ := index.Find(pathOf(t, "$[0].a"))
	if row.Type() != "mixed" || row.Count() != 2 || row.Total() != 3 || row.KindCount(values.NullKind) != 1 {
		t.Fatalf("mixed child statistics: type %s, count %d/%d", row.Type(), row.Count(), row.Total())
	}
	placeholder, ok := index.Find(pathOf(t, `$[][""][]`))
	if !ok || placeholder.Type() != "empty" || placeholder.Count() != 0 || placeholder.Total() != 1 {
		t.Fatal("empty arrays must have an unobserved element shape")
	}
	frequency := structure.Index(structure.StructureInput{Root: root, Order: structure.OrderFrequency})
	if got := rowPaths(frequency.Rows()); got[2] != "$[].a" {
		t.Fatalf("frequency order did not rank the most common field first: %v", got)
	}
	if got := pathTexts(frequency.DocumentOrder([]values.Path{pathOf(t, "$[1].a"), pathOf(t, "$[0].z")})); !slices.Equal(got, []string{"$[0].z", "$[1].a"}) {
		t.Fatalf("document ranking changed when using a separate display order: %v", got)
	}
}

func TestShapePathExpansionKeepsExplicitIndexes(t *testing.T) {
	root := array(object(field("code", scalar("object")), field("empty", array())), array(object(field("nested", scalar("array")))))
	index := structure.Index(structure.StructureInput{Root: root})
	relative := index.RootRelative([]values.Path{pathOf(t, "code"), pathOf(t, "nested"), pathOf(t, "$[0]")})
	wantRelative := []string{"$[].code", "$[][].nested", "$[0]"}
	if got := pathTexts(relative); !slices.Equal(got, wantRelative) {
		t.Fatalf("root-relative paths = %v, want %v", got, wantRelative)
	}
	expanded := index.ExpandPaths([]values.Path{pathOf(t, "$[0]"), pathOf(t, "missing"), pathOf(t, "$[0].code")})
	wantExpanded := []string{"$[0].code", "$[0].empty[]", "$[0][].nested", "missing"}
	if got := pathTexts(expanded); !slices.Equal(got, wantExpanded) {
		t.Fatalf("expanded paths = %v, want %v", got, wantExpanded)
	}
}

func rowPaths(rows structure.ShapeRows) []string {
	var paths []string
	for i := 0; i < rows.ItemCount(); i++ {
		row, _ := rows.At(i)
		paths = append(paths, row.Path().String())
	}
	return paths
}

func pathTexts(paths []values.Path) []string {
	out := make([]string, len(paths))
	for i, path := range paths {
		out[i] = path.String()
	}
	return out
}
