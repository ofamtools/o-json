// Package fs is the documents engine's file and stream adapter.
package fs

import (
	"context"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
)

// Read reads an explicit stream or the bytes at path.
func Read(ctx context.Context, path string, stream io.Reader) ([]byte, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	if stream != nil {
		return io.ReadAll(stream)
	}
	return os.ReadFile(path)
}

func Missing(err error) bool { return errors.Is(err, fs.ErrNotExist) }

type Entry struct {
	name      string
	directory bool
}

func (e Entry) Name() string { return e.name }
func (e Entry) IsDir() bool  { return e.directory }

// List returns a directory's named entries.
func List(ctx context.Context, directory string) ([]Entry, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	entries, err := os.ReadDir(directory)
	if err != nil {
		return nil, err
	}
	result := make([]Entry, len(entries))
	for i, entry := range entries {
		result[i] = Entry{name: entry.Name(), directory: entry.IsDir()}
	}
	return result, nil
}

// EnsureDir creates dir and any missing parent directories.
func EnsureDir(dir string) error {
	return os.MkdirAll(dir, 0o755)
}

// WriteAtomic writes through a sibling temp, keeping mode and symlink identity.
func WriteAtomic(path string, data []byte) error {
	return writeAtomic(path, data, os.Rename)
}

func writeAtomic(path string, data []byte, rename func(string, string) error) error {
	target, mode, err := resolveTarget(path)
	if err != nil {
		return err
	}
	temporary, err := os.CreateTemp(filepath.Dir(target), "."+filepath.Base(target)+".*.tmp")
	if err != nil {
		return err
	}
	if err := fillTemporary(temporary, data, mode); err != nil {
		os.Remove(temporary.Name())
		return err
	}
	if err := rename(temporary.Name(), target); err != nil {
		os.Remove(temporary.Name())
		return err
	}
	return nil
}

func resolveTarget(path string) (string, fs.FileMode, error) {
	target := path
	if real, err := filepath.EvalSymlinks(path); err == nil {
		target = real
	}
	mode := fs.FileMode(0o644)
	if st, err := os.Stat(target); err == nil {
		if st.IsDir() {
			return "", 0, fmt.Errorf("%s is a directory", path)
		}
		mode = st.Mode().Perm()
	}
	return target, mode, nil
}

func fillTemporary(file *os.File, data []byte, mode fs.FileMode) (err error) {
	defer func() {
		if closeErr := file.Close(); err == nil {
			err = closeErr
		}
	}()
	if _, err := file.Write(data); err != nil {
		return err
	}
	if err := file.Chmod(mode); err != nil {
		return err
	}
	return file.Sync()
}

// SamePath compares normalized paths and inode identity.
func SamePath(a, b string) bool {
	if normalized(a) == normalized(b) {
		return true
	}
	first, firstErr := os.Stat(a)
	second, secondErr := os.Stat(b)
	return firstErr == nil && secondErr == nil && os.SameFile(first, second)
}

func normalized(path string) string {
	if real, err := filepath.EvalSymlinks(path); err == nil {
		path = real
	}
	absolute, _ := filepath.Abs(path)
	return absolute
}
