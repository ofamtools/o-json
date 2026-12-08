package values_test

import (
	"encoding/json"
	"testing"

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

func TestCanonicalPathRoundTrip(t *testing.T) {
	cases := []struct{ input, want string }{
		{"  $.  ", "$"},
		{`$[""]["[]"]["a.b"]["0"]`, `$[""]["[]"]["a.b"]["0"]`},
		{`$.orders[ +002 ].items[].sku`, `orders[2].items[].sku`},
		{`$[].a_2["a][b"]["🦊"]`, `$[].a_2["a][b"]["🦊"]`},
		{`data["\u007f"]["\u2028"]["\"\\"]`, "data[\"\\u007f\"][\"\u2028\"][\"\\\"\\\\\"]"},
	}
	for _, tc := range cases {
		t.Run(tc.input, func(t *testing.T) {
			path := pathOf(t, tc.input)
			if text := path.String(); text != tc.want {
				t.Fatalf("canonical path = %q, want %q", text, tc.want)
			}
			raw, err := json.Marshal(path)
			if err != nil {
				t.Fatal(err)
			}
			var roundTrip values.Path
			if err := json.Unmarshal(raw, &roundTrip); err != nil {
				t.Fatal(err)
			}
			if !roundTrip.Equal(path) {
				t.Fatalf("JSON round trip changed %s to %s", path, roundTrip)
			}
		})
	}
}

func TestPathPatternAndPrefixUseTypedSteps(t *testing.T) {
	path := pathOf(t, `$["[]"][4]["0"]`)
	pattern := pathOf(t, `$["[]"][]["0"]`)
	if !pattern.Matches(path) || path.Matches(pattern) || !path.Wild().Equal(pattern) {
		t.Fatalf("typed path match failed for %s and %s", path, pattern)
	}
	if pattern.Matches(pathOf(t, `$[][4]["0"]`)) || pattern.Matches(pathOf(t, `$["[]"][4][0]`)) {
		t.Fatal("a literal key matched an array step")
	}
	prefix, ok := path.Parent()
	if !ok || prefix.String() != `$["[]"][4]` {
		t.Fatalf("parent = %s, %v", prefix, ok)
	}
	sibling := prefix.Child(values.NewSegment(values.SegmentInput{Key: "other"}))
	if sibling.String() != `$["[]"][4].other` || path.String() != `$["[]"][4]["0"]` {
		t.Fatalf("extending prefix changed path or sibling: %s, %s", path, sibling)
	}
}

func TestInvalidPathLeavesReceiverUntouched(t *testing.T) {
	path := pathOf(t, "original")
	for _, raw := range []string{`"a."`, `"a[]b"`, `"a[-1]"`, `"a[\"x\" ]"`, `17`} {
		if json.Unmarshal([]byte(raw), &path) == nil {
			t.Errorf("%s was accepted", raw)
		}
		if path.String() != "original" {
			t.Fatalf("%s changed receiver to %s", raw, path)
		}
	}
}
