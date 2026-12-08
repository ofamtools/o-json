package structure_test

import (
	"strings"
	"testing"

	"ofam.dev/o-json/subsystems/structure"
)

func TestFoldSpansRetainOriginalByteCoordinates(t *testing.T) {
	raw := "{\n  \"é}\": [\n    \"[ \\\" ]\",\n    {}\n  ]\n}"
	rev := revision()
	folds := structure.Index(structure.StructureInput{Revision: rev, Raw: raw}).FoldSpans()
	if folds.ItemCount() != 2 {
		t.Fatalf("got %d folds, want 2", folds.ItemCount())
	}
	fold, ok := folds.Enclosing(2)
	span := fold.Span()
	start := strings.Index(raw, "[")
	end := strings.LastIndex(raw, "]") + 1
	if !ok || span.Start() != start || span.End() != end || span.Source() != rev.Ref() {
		t.Fatalf("nested fold = [%d,%d), want [%d,%d)", span.Start(), span.End(), start, end)
	}
	if fold.Depth() != 1 || fold.Opener() != '[' || fold.OpenLine() != 1 || fold.CloseLine() != 4 {
		t.Fatal("wrong fold topology")
	}
	if !span.Contains(start) || span.Contains(end) {
		t.Fatal("fold span must be inclusive at start and exclusive at end")
	}
}
