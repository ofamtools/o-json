package transforms_test

import (
	"testing"

	"ofam.dev/o-json/subsystems/formats"
	"ofam.dev/o-json/subsystems/transforms"
	"ofam.dev/o-json/subsystems/values"
)

func parse(t *testing.T, text string) values.Path {
	t.Helper()
	path, err := values.ParsePath(text)
	if err != nil {
		t.Fatal(err)
	}
	return path
}

func TestPipelinePathRemap(t *testing.T) {
	decode := func(raw string) (values.Value, error) {
		result, err := formats.Decode(values.DecodeInput{Raw: raw, Format: "json"})
		return result.Value(), err
	}
	encode := func(v values.Value) ([]byte, error) {
		return formats.Encode(values.EncodeInput{Value: v, Format: "json"})
	}
	root, err := decode(`{"rows":[{"n":2,"name":"two"},{"n":1,"name":"one"},{"n":1,"name":"also one"}]}`)
	if err != nil {
		t.Fatal(err)
	}
	revision := values.NewRevision(values.Ref{Kind: "document", ID: "test"}, 7)
	change, err := transforms.Evaluate(values.TransformInput{
		Root: root, Revision: revision, JSON: values.JSONCodec{Encode: encode, Decode: decode},
		Recipe: values.RecipeInput{Steps: []values.Step{
			{Kind: "scope", Path: parse(t, "rows")},
			{Kind: "sort", Field: "n"},
			{Kind: "rename", Field: "name", Name: "label"},
			{Kind: "filter", Mode: "eq", Field: "n", Query: "1"},
		}},
	})
	if err != nil {
		t.Fatal(err)
	}
	from, to := parse(t, "rows[2].name"), parse(t, "rows[1].label")
	if target, ok := change.Remap(from); !ok || !target.Equal(to) {
		t.Fatalf("forward path = %v, %v, want %v", target, ok, to)
	}
	if target, ok := change.InverseRemap(to); !ok || !target.Equal(from) {
		t.Fatalf("inverse path = %v, %v, want %v", target, ok, from)
	}
	if _, ok := change.Remap(parse(t, "rows[0].name")); ok {
		t.Fatal("filtered source retained a fabricated destination")
	}
}
