package main

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"go/ast"
	"go/importer"
	"go/parser"
	"go/token"
	"go/types"
	"io"
	"io/fs"
	"os"
	"os/exec"
	"path"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"
)

type stage3File struct {
	name string
	ast  *ast.File
}

type stage3Source struct {
	root, module string
	fset         *token.FileSet
	files        []stage3File
}

type stage3Issues []string

func (i *stage3Issues) add(loc, format string, args ...any) {
	*i = append(*i, loc+": "+fmt.Sprintf(format, args...))
}

func (s *stage3Source) report(t *testing.T, issues stage3Issues) {
	t.Helper()
	slices.Sort(issues)
	for _, issue := range slices.Compact(issues) {
		t.Error(issue)
	}
}

func (s *stage3Source) at(pos token.Pos) string {
	p := s.fset.PositionFor(pos, false)
	return fmt.Sprintf("%s:%d:%d", p.Filename, p.Line, p.Column)
}

func (s *stage3Source) hasPackage(dir string) bool {
	return slices.ContainsFunc(s.files, func(file stage3File) bool { return path.Dir(file.name) == dir })
}

var stage3ReadSources = sync.OnceValues(func() (*stage3Source, error) {
	root, err := os.Getwd()
	if err != nil {
		return nil, err
	}
	mod, err := os.ReadFile(filepath.Join(root, "go.mod"))
	if err != nil {
		return nil, err
	}
	s := &stage3Source{root: root, fset: token.NewFileSet()}
	for line := range strings.SplitSeq(string(mod), "\n") {
		words := strings.Fields(line)
		if len(words) >= 2 && words[0] == "module" {
			s.module = strings.Trim(words[1], `"`)
			break
		}
	}
	if s.module == "" {
		return nil, fmt.Errorf("missing go.mod module directive")
	}
	err = filepath.WalkDir(root, func(full string, entry fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if entry.IsDir() {
			if full != root && (strings.HasPrefix(entry.Name(), ".") || strings.HasPrefix(entry.Name(), "_") ||
				entry.Name() == "testdata" || entry.Name() == "vendor") {
				return filepath.SkipDir
			}
			return nil
		}
		if !strings.HasSuffix(entry.Name(), ".go") || strings.HasSuffix(entry.Name(), "_test.go") {
			return nil
		}
		relative, err := filepath.Rel(root, full)
		if err != nil {
			return err
		}
		name := filepath.ToSlash(relative)
		body, err := os.ReadFile(full)
		if err != nil {
			return err
		}
		return s.parse(name, body)
	})
	return s, err
})

func (s *stage3Source) parse(name string, body []byte) error {
	tree, err := parser.ParseFile(s.fset, name, body, parser.ParseComments|parser.SkipObjectResolution)
	if err != nil {
		return err
	}
	s.files = append(s.files, stage3File{name, tree})
	return nil
}

func stage3Sources(t *testing.T) *stage3Source {
	t.Helper()
	s, err := stage3ReadSources()
	if err != nil {
		t.Fatal(err)
	}
	return s
}

// Invoked under the repo test process, inheriting the heavy wrapper when used.
// A checked subprocess only supplies Go toolchain metadata and export files.
func (s *stage3Source) goTool(args ...string) ([]byte, error) {
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
	defer cancel()
	cmd := exec.CommandContext(ctx, "go", args...)
	cmd.Dir = s.root
	cmd.Env = append(os.Environ(), "GOWORK=off")
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	result, err := cmd.Output()
	if err != nil {
		return nil, fmt.Errorf("go %s: %w: %s", strings.Join(args, " "), err, stderr.String())
	}
	return result, nil
}

var stage3ReadStdlib = sync.OnceValues(func() (map[string]bool, error) {
	s, err := stage3ReadSources()
	if err != nil {
		return nil, err
	}
	data, err := s.goTool("list", "std")
	if err != nil {
		return nil, err
	}
	stdlib := map[string]bool{}
	for _, name := range strings.Fields(string(data)) {
		stdlib[name] = true
	}
	return stdlib, nil
})

func stage3Stdlib(t *testing.T) map[string]bool {
	t.Helper()
	stdlib, err := stage3ReadStdlib()
	if err != nil {
		t.Fatal(err)
	}
	return stdlib
}

type stage3Package struct {
	pkg    *types.Package
	info   *types.Info
	files  []stage3File
	issues stage3Issues
}

type stage3PackageMeta struct {
	ImportPath string
	Export     string
	GoFiles    []string
	CgoFiles   []string
	Error      *struct{ Err string }
}

type stage3Typed struct {
	*stage3Source
	packages map[string]*stage3Package
	metadata map[string]stage3PackageMeta
	ext      types.Importer
}

var stage3ReadTypes = sync.OnceValues(func() (*stage3Typed, error) {
	s, err := stage3ReadSources()
	if err != nil {
		return nil, err
	}
	body, err := s.goTool("list", "-e", "-deps", "-export", "-json", "./...")
	if err != nil {
		return nil, err
	}
	result := &stage3Typed{s, map[string]*stage3Package{}, map[string]stage3PackageMeta{}, nil}
	decoder := json.NewDecoder(bytes.NewReader(body))
	for {
		var meta stage3PackageMeta
		err := decoder.Decode(&meta)
		if err == io.EOF {
			break
		}
		if err != nil {
			return nil, err
		}
		result.metadata[meta.ImportPath] = meta
	}
	result.ext = importer.ForCompiler(s.fset, "gc", func(importPath string) (io.ReadCloser, error) {
		meta := result.metadata[importPath]
		if meta.Export == "" {
			if meta.Error != nil {
				return nil, fmt.Errorf("%s: %s", importPath, meta.Error.Err)
			}
			return nil, fmt.Errorf("missing export data for %s", importPath)
		}
		return os.Open(meta.Export)
	})
	for _, dir := range s.directories() {
		result.load(s.importPath(dir))
	}
	return result, nil
})

func (s *stage3Source) directories() []string {
	var dirs []string
	for _, file := range s.files {
		dirs = append(dirs, path.Dir(file.name))
	}
	slices.Sort(dirs)
	return slices.Compact(dirs)
}

func (s *stage3Source) importPath(dir string) string {
	if dir == "." {
		return s.module
	}
	return s.module + "/" + dir
}

func stage3Types(t *testing.T) *stage3Typed {
	t.Helper()
	s, err := stage3ReadTypes()
	if err != nil {
		t.Fatal(err)
	}
	return s
}

func (s *stage3Typed) Import(name string) (*types.Package, error) {
	if name != s.module && !strings.HasPrefix(name, s.module+"/") {
		return s.ext.Import(name)
	}
	if p, exists := s.packages[name]; exists && p.pkg == nil {
		return nil, fmt.Errorf("%s has incomplete type information (missing inputs or import cycle)", name)
	}
	p := s.load(name)
	if p.pkg == nil {
		return nil, fmt.Errorf("%s has no active source", name)
	}
	return p.pkg, nil
}

func (s *stage3Typed) load(name string) *stage3Package {
	if p, exists := s.packages[name]; exists {
		return p
	}
	p := &stage3Package{info: &types.Info{
		Defs: map[*ast.Ident]types.Object{}, Uses: map[*ast.Ident]types.Object{},
		Types: map[ast.Expr]types.TypeAndValue{}, Selections: map[*ast.SelectorExpr]*types.Selection{},
	}}
	s.packages[name] = p
	dir := strings.TrimPrefix(strings.TrimPrefix(name, s.module), "/")
	if dir == "" {
		dir = "."
	}
	meta := s.metadata[name]
	if len(meta.CgoFiles) > 0 {
		p.issues.add(dir, "cgo source crosses the adapter/type-analysis boundary: %v", meta.CgoFiles)
	}
	var trees []*ast.File
	for _, file := range s.files {
		if path.Dir(file.name) == dir && slices.Contains(meta.GoFiles, path.Base(file.name)) {
			p.files = append(p.files, file)
			trees = append(trees, file.ast)
		}
	}
	if len(trees) == 0 {
		p.issues.add(dir, "no active Go files for typed checks")
		if meta.Error != nil {
			p.issues.add(dir, "%s", meta.Error.Err)
		}
		return p
	}
	config := types.Config{Importer: s, Sizes: types.SizesFor("gc", runtime.GOARCH)}
	config.Error = func(err error) {
		if te, ok := err.(types.Error); ok {
			p.issues.add(s.at(te.Pos), "type check: %s", te.Msg)
		} else {
			p.issues.add(dir, "type check: %v", err)
		}
	}
	p.pkg, _ = config.Check(name, s.fset, trees, p.info)
	return p
}
