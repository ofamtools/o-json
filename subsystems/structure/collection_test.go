package structure_test

import (
	"slices"
	"testing"

	"ofam.dev/o-json/subsystems/structure"
	"ofam.dev/o-json/subsystems/values"
)

func pathOf(t *testing.T, text string) values.Path {
	t.Helper()
	path, err := values.ParsePath(text)
	if err != nil {
		t.Fatal(err)
	}
	return path
}

func object(fields ...values.Field) values.Value {
	return values.NewValue(values.ValueInput{Kind: values.ObjectKind, Fields: fields})
}

func array(elements ...values.Value) values.Value {
	return values.NewValue(values.ValueInput{Kind: values.ArrayKind, Elements: elements})
}

func field(key string, value values.Value) values.Field {
	return values.Field{Key: key, Value: value}
}

func scalar(text string) values.Value {
	return values.NewValue(values.ValueInput{
		Kind:   values.StringKind,
		Scalar: values.NewScalar(values.ScalarInput{String: text}),
	})
}

func revision() values.Revision {
	return values.NewRevision(values.Ref{Kind: "document", ID: "orders"}, 8)
}

func ordersDocument() values.Value {
	item := object(field("sku", scalar("same")))
	nullSKU := object(field("sku", values.Value{}))
	return object(field("orders", array(
		object(field("items", array(object(), item))),
		object(field("items", array())),
		object(field("items", array(item, nullSKU))),
	)))
}

func TestCollectionRetainsConcretePaths(t *testing.T) {
	rev := revision()
	matches := structure.Collect(structure.CollectionInput{
		Root: ordersDocument(), Revision: rev, Pattern: pathOf(t, "orders[].items[].sku"),
	})
	var paths []string
	for i := 0; i < matches.ItemCount(); i++ {
		match, _ := matches.At(i)
		paths = append(paths, match.Path().String())
		if location := match.Location(); location.Ref() != rev.Ref() || !location.Revision().Equal(rev) {
			t.Fatalf("match %s lost its source revision", match.Path())
		}
	}
	want := []string{"orders[0].items[1].sku", "orders[2].items[0].sku", "orders[2].items[1].sku"}
	if !slices.Equal(paths, want) {
		t.Fatalf("paths = %v, want %v", paths, want)
	}
	last, _ := matches.At(2)
	if last.Value().Kind() != values.NullKind {
		t.Fatal("present null did not survive collection")
	}
}

func TestCollectionSeparatesLiteralKeysAndEmptyArrays(t *testing.T) {
	root := object(field("", object(field("[]", array(values.Value{})))), field("empty", array()))
	for _, tc := range []struct {
		pattern string
		count   int
	}{
		{`$[""]["[]"][]`, 1},
		{`$[""][][]`, 0},
		{"empty[]", 0},
		{"missing", 0},
		{"$", 1},
	} {
		matches := structure.New().Collect(structure.CollectionInput{
			Root: root, Revision: revision(), Pattern: pathOf(t, tc.pattern),
		})
		if got := matches.ItemCount(); got != tc.count {
			t.Errorf("%s: got %d matches, want %d", tc.pattern, got, tc.count)
		}
	}
}
