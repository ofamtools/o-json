package fs

import (
	"errors"
	"os"
	"path/filepath"
	"testing"
)

func TestWriteAtomicPreservesModeAndCleansFailedRename(t *testing.T) {
	dir := t.TempDir()
	target := filepath.Join(dir, "doc.json")
	if err := os.WriteFile(target, []byte(`{"v":1}`), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := WriteAtomic(target, []byte(`{"v":2}`)); err != nil {
		t.Fatalf("WriteAtomic: %v", err)
	}
	info, err := os.Stat(target)
	if err != nil {
		t.Fatal(err)
	}
	if got := info.Mode().Perm(); got != 0o600 {
		t.Fatalf("mode = %o, want 0600", got)
	}
	data, err := os.ReadFile(target)
	if err != nil || string(data) != `{"v":2}` {
		t.Fatalf("saved data = %q (%v), want updated json", string(data), err)
	}

	failErr := errors.New("injected rename failure")
	if err := writeAtomic(target, []byte(`{"v":3}`), func(string, string) error { return failErr }); !errors.Is(err, failErr) {
		t.Fatalf("writeAtomic err = %v, want injected failure", err)
	}
	entries, err := os.ReadDir(dir)
	if err != nil {
		t.Fatal(err)
	}
	if len(entries) != 1 || entries[0].Name() != "doc.json" {
		t.Fatalf("temp file left behind after failed rename: %v", entries)
	}
	after, err := os.ReadFile(target)
	if err != nil || string(after) != `{"v":2}` {
		t.Fatalf("target changed after failed rename: %q (%v)", string(after), err)
	}
}
