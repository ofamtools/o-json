package values_test

import (
	"encoding/json"
	"testing"

	"ofam.dev/o-json/subsystems/values"
)

func TestValueIsImmutable(t *testing.T) {
	number := values.NewValue(values.ValueInput{
		Kind:   values.NumberKind,
		Scalar: values.NewScalar(values.ScalarInput{Number: json.Number("9007199254740993.00e-2")}),
	})
	elements := []values.Value{number}
	array := values.NewValue(values.ValueInput{Kind: values.ArrayKind, Elements: elements})
	fields := []values.Field{{Key: "[]", Value: array}, {Key: "middle", Value: number}, {Key: "[]", Value: values.Value{}}}
	object := values.NewValue(values.ValueInput{Kind: values.ObjectKind, Fields: fields})
	fields[0].Key = "changed"
	fields[2].Value = number
	elements[0] = values.Value{}

	children := object.Children()
	first, _ := children.At(0)
	second, _ := children.At(1)
	if children.ItemCount() != 2 || first.Segment().Text() != `["[]"]` || second.Segment().Text() != "middle" {
		t.Fatal("duplicates must retain their first key position")
	}
	if value, found := pathOf(t, `$["[]"]`).Lookup(object); !found || value.Kind() != values.NullKind {
		t.Fatal("duplicate key did not retain its final null")
	}
	got, ok := pathOf(t, "$[0]").Lookup(array)
	if scalar, scalarOK := got.Scalar(); !ok || !scalarOK || scalar.Number() != "9007199254740993.00e-2" {
		t.Fatalf("array changed or number token lost: %q", scalar.Number())
	}
}

func TestScalarCopiesInput(t *testing.T) {
	input := values.ScalarInput{Bool: true}
	boolean := values.NewValue(values.ValueInput{Kind: values.BoolKind, Scalar: values.NewScalar(input)})
	input.Bool = false
	payload, ok := boolean.Scalar()
	if !ok || !payload.Bool() {
		t.Fatal("bool payload changed after editing the input")
	}

	text := values.NewValue(values.ValueInput{
		Kind:   values.StringKind,
		Scalar: values.NewScalar(values.ScalarInput{String: "abc"}),
	})
	payload, ok = text.Scalar()
	if !ok || payload.String() != "abc" {
		t.Fatal("string payload did not survive construction")
	}
}

func TestValueDistinguishesNullAndMissing(t *testing.T) {
	root := values.NewValue(values.ValueInput{Kind: values.ObjectKind, Fields: []values.Field{{Key: "0"}}})
	for _, text := range []string{`$[0]`, `$[]`, `missing`} {
		if _, ok := pathOf(t, text).Lookup(root); ok {
			t.Errorf("%s matched the object key \"0\"", text)
		}
	}
	value, ok := pathOf(t, `$["0"]`).Lookup(root)
	if _, scalarOK := value.Scalar(); !ok || !scalarOK || value.Kind() != values.NullKind {
		t.Fatal("present null must be available as a scalar")
	}
}
