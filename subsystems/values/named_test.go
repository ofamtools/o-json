package values_test

import (
	"slices"
	"testing"

	"ofam.dev/o-json/subsystems/values"
)

func TestNamedLifecycle(t *testing.T) {
	var catalog values.Named[int]
	if err := catalog.Register("z", 1); err != nil {
		t.Fatal(err)
	}
	if err := catalog.Register("a", 2); err != nil {
		t.Fatal(err)
	}
	if catalog.Register("a", 3) == nil || catalog.Register("", 3) == nil {
		t.Fatal("invalid registration accepted")
	}
	keys := catalog.Keys()
	if !slices.Equal(keys, []string{"a", "z"}) {
		t.Fatalf("keys = %v", keys)
	}
	keys[0] = "unrelated"
	if found, ok := catalog.Get("a"); found != 2 || !ok {
		t.Fatal("published item or catalog changed")
	}
	if removed, ok := catalog.Remove("a"); removed != 2 || !ok {
		t.Fatal("removal lost registered item")
	}
	if _, ok := catalog.Get("a"); ok {
		t.Fatal("removed item remains published")
	}
}
