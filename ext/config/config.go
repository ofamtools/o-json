// Package config reads definition sources and atomically writes overrides.
package config

import (
	"context"
	"errors"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"strings"
)

// File holds one source document before normalization.
type File struct {
	name string
	data []byte
}

func (f File) Path() string { return f.name }
func (f File) Data() []byte { return f.data }

func (f File) inDirectory(dir string) File {
	f.name = filepath.Join(dir, f.name)
	return f
}

// Read reads the JSON and JSONC files immediately under dir.
func Read(ctx context.Context, source fs.FS, dir string) ([]File, error) {
	entries, err := fs.ReadDir(source, dir)
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	var files []File
	for _, entry := range entries {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		if entry.IsDir() || !isJSON(entry.Name()) {
			continue
		}
		name := path.Join(dir, entry.Name())
		data, err := fs.ReadFile(source, name)
		if err != nil {
			return nil, err
		}
		files = append(files, File{name: name, data: data})
	}
	return files, nil
}

func isJSON(name string) bool {
	ext := strings.ToLower(path.Ext(name))
	return ext == ".json" || ext == ".jsonc"
}

// ReadDir reads an override directory and attaches its absolute source paths.
func ReadDir(ctx context.Context, dir string) ([]File, error) {
	if dir == "" {
		return nil, nil
	}
	files, err := Read(ctx, os.DirFS(dir), ".")
	for i := range files {
		files[i] = files[i].inDirectory(dir)
	}
	return files, err
}

// Persist replaces an override file using a temporary file in the same
// directory, so a reader always sees a complete document.
func Persist(ctx context.Context, file string, data []byte) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	dir := filepath.Dir(file)
	if err := os.MkdirAll(dir, 0700); err != nil {
		return err
	}
	tmp, err := os.CreateTemp(dir, ".definitions-*")
	if err != nil {
		return err
	}
	defer os.Remove(tmp.Name())
	writeErr := write(tmp, data)
	if err := errors.Join(writeErr, tmp.Close()); err != nil {
		return err
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	return os.Rename(tmp.Name(), file)
}

func write(file *os.File, data []byte) error {
	if _, err := file.Write(data); err != nil {
		return err
	}
	return file.Sync()
}
