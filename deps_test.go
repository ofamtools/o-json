package main

import (
	"go/ast"
	"go/token"
	"go/types"
	"path"
	"slices"
	"strconv"
	"strings"
	"testing"
)

type stage3Verb struct {
	name, constructor, method string
}

type stage3Peer struct {
	name, entry string
	named       bool
	verbs       []stage3Verb
	peers       []string
}

func lifecycle(names ...string) []stage3Verb {
	verbs := make([]stage3Verb, len(names))
	for i, name := range names {
		verbs[i] = stage3Verb{name: name}
	}
	return verbs
}

// Stage 2 boundary matrix. Adding a peer or capability changes this manifest
// together with the canonical contract; directory contents never grant access.
var stage3Peers = []stage3Peer{
	{"catalog", "Catalog", true, lifecycle("Load", "Resolve", "Apply"), nil},
	{"documents", "Documents", true, lifecycle("Open", "Apply", "Inspect"), []string{"formats"}},
	{"formats", "Formats", false, []stage3Verb{{"Decode", "NewCodec", "Decode"}, {"Encode", "NewExportPlan", "Encode"}}, nil},
	{"presentation", "Presentation", false, []stage3Verb{{"Project", "NewProjection", "Build"}}, nil},
	{"queries", "Queries", true, lifecycle("Run", "Cancel", "Generate"), []string{"formats", "transforms"}},
	{"readers", "Readers", false, []stage3Verb{{"Project", "NewTimeline", "Project"}}, nil},
	{"structure", "Structure", false, []stage3Verb{{"Index", "NewShapeIndex", "Build"}, {"Collect", "NewCollection", "Matches"}}, nil},
	{"transforms", "Transforms", false, []stage3Verb{{"Evaluate", "NewPipeline", "Evaluate"}, {"Project", "NewRelationPlan", "Project"}}, []string{"structure"}},
	{"workspace", "Workspace", true, lifecycle("Start", "Dispatch", "Snapshot"), []string{"catalog", "documents", "formats", "queries", "readers", "structure", "transforms"}},
}

type stage3Adapter struct {
	name, owner string
	engineFiles []string
	effects     []string
}

var stage3Adapters = []stage3Adapter{
	{"browser", "workspace", []string{"engine.go"}, []string{"os/exec", "runtime"}},
	{"clipboard", "workspace", []string{"engine.go"}, []string{"os/exec", "runtime"}},
	{"config", "catalog", []string{"engine.go"}, []string{"embed", "io/fs", "os"}},
	{"fs", "documents", []string{"engine.go"}, []string{"io/fs", "os"}},
	{"jq", "queries", []string{"engine.go"}, []string{"os", "os/exec", "syscall"}},
	{"jsonc", "formats", []string{"engine.go"}, []string{"ofam.dev/ochazuke/config"}},
	{"terminal", "workspace", []string{"engine.go"}, []string{"os", "os/exec", "syscall", "charm.land/bubbletea/v2", "ofam.dev/ochazuke/tea", "github.com/charmbracelet/x/term"}},
}

func stage3PeerNamed(name string) (stage3Peer, bool) {
	for _, peer := range stage3Peers {
		if peer.name == name {
			return peer, true
		}
	}
	return stage3Peer{}, false
}

func stage3AdapterNamed(name string) (stage3Adapter, bool) {
	for _, adapter := range stage3Adapters {
		if adapter.name == name {
			return adapter, true
		}
	}
	return stage3Adapter{}, false
}

func TestSubsystemLayout(t *testing.T) {
	s := stage3Sources(t)
	s.report(t, s.layout())
	for _, edge := range s.edges() {
		t.Logf("%s imports %s", edge.from, edge.to)
	}
}

func (s *stage3Source) layout() stage3Issues {
	var issues stage3Issues
	roots := map[string]map[string]bool{}
	for _, file := range s.files {
		dir := path.Dir(file.name)
		if dir == "ext" || dir == "subsystems" {
			issues.add(file.name, "retired wrapper package at %s", dir)
		}
		if !strings.HasPrefix(dir, "subsystems/") && !strings.HasPrefix(dir, "ext/") {
			continue
		}
		layer, name, _ := strings.Cut(dir, "/")
		_, peer := stage3PeerNamed(name)
		_, adapter := stage3AdapterNamed(name)
		if (layer == "subsystems" && !peer && name != "values") || (layer == "ext" && !adapter) {
			issues.add(file.name, "unknown or nested %s package %s", layer, dir)
			continue
		}
		if file.ast.Name.Name != name {
			issues.add(file.name, "package %s must be named %s", dir, name)
		}
		if roots[dir] == nil {
			roots[dir] = map[string]bool{}
		}
		roots[dir][path.Base(file.name)] = true
	}
	for _, file := range s.files {
		ast.Inspect(file.ast, func(n ast.Node) bool {
			if id, ok := n.(*ast.Ident); ok && strings.Contains(id.Name, "Facade") {
				issues.add(s.at(id.Pos()), "retired Facade name %s", id.Name)
			}
			return true
		})
	}
	for _, peer := range stage3Peers {
		dir := "subsystems/" + peer.name
		if entry := peer.name + ".go"; !roots[dir][entry] {
			issues.add(dir+"/"+entry, "missing canonical peer file")
		}
		if peer.named && !roots[dir]["named.go"] {
			issues.add(dir+"/named.go", "missing named catalog file")
		}
		if !peer.named && roots[dir]["named.go"] {
			issues.add(dir+"/named.go", "stateless peer must place mirrors in its entry or a domain file")
		}
	}
	if len(roots["subsystems/values"]) == 0 {
		issues.add("subsystems/values", "missing values package")
	}
	return issues
}

type stage3Edge struct{ from, to string }

func (s *stage3Source) edges() []stage3Edge {
	edges := map[stage3Edge]bool{}
	for _, file := range s.files {
		for _, imp := range file.ast.Imports {
			edges[stage3Edge{path.Dir(file.name), stage3Import(imp)}] = true
		}
	}
	var sorted []stage3Edge
	for edge := range edges {
		sorted = append(sorted, edge)
	}
	slices.SortFunc(sorted, func(a, b stage3Edge) int {
		if a.from != b.from {
			return strings.Compare(a.from, b.from)
		}
		return strings.Compare(a.to, b.to)
	})
	return sorted
}

func stage3Import(imp *ast.ImportSpec) string {
	name, _ := strconv.Unquote(imp.Path.Value)
	return name
}

func TestValuesPure(t *testing.T) {
	s := stage3Sources(t)
	s.report(t, s.valuesPure(stage3Stdlib(t)))
	if s.hasPackage("subsystems/values") {
		s.report(t, stage3Types(t).effectSelectors("subsystems/values"))
	}
}

func (s *stage3Source) valuesPure(stdlib map[string]bool) stage3Issues {
	var issues stage3Issues
	for _, file := range s.files {
		if path.Dir(file.name) != "subsystems/values" {
			continue
		}
		for _, imp := range file.ast.Imports {
			name := stage3Import(imp)
			if !stdlib[name] || stage3EffectPackage(name) || name == "io/fs" {
				issues.add(s.at(imp.Pos()), "values cannot import %s", name)
			}
		}
		for _, decl := range file.ast.Decls {
			gen, ok := decl.(*ast.GenDecl)
			if !ok || gen.Tok != token.VAR {
				continue
			}
			for _, spec := range gen.Specs {
				value := spec.(*ast.ValueSpec)
				for _, name := range value.Names {
					if name.Name != "_" || len(value.Values) > 0 && !stage3InterfaceAssertion(value) {
						issues.add(s.at(name.Pos()), "values has package-level mutable state or initializer %s", name.Name)
					}
				}
			}
		}
	}
	return issues
}

func stage3InterfaceAssertion(spec *ast.ValueSpec) bool {
	if spec.Type == nil || len(spec.Names) != 1 || len(spec.Values) != 1 {
		return false
	}
	switch expr := spec.Values[0].(type) {
	case *ast.CompositeLit:
		return len(expr.Elts) == 0
	case *ast.CallExpr:
		return len(expr.Args) == 1 && stage3Nil(expr.Args[0])
	}
	return false
}

func stage3Nil(expr ast.Expr) bool {
	id, ok := ast.Unparen(expr).(*ast.Ident)
	return ok && id.Name == "nil"
}

func TestExtBoundary(t *testing.T) {
	s := stage3Sources(t)
	s.report(t, s.extBoundary())
	s.report(t, stage3Types(t).effectSelectors(""))
}

func (s *stage3Source) extBoundary() stage3Issues {
	var issues stage3Issues
	used := map[string]bool{}
	for _, file := range s.files {
		dir := path.Dir(file.name)
		adapter, inAdapter := stage3AdapterNamed(strings.TrimPrefix(dir, "ext/"))
		inAdapter = inAdapter && strings.HasPrefix(dir, "ext/")
		for _, imp := range file.ast.Imports {
			target := stage3Import(imp)
			if name, ok := strings.CutPrefix(target, s.module+"/ext/"); ok {
				contract, exists := stage3AdapterNamed(name)
				if exists && dir == "subsystems/"+contract.owner && slices.Contains(contract.engineFiles, path.Base(file.name)) {
					used[name] = true
				} else {
					issues.add(s.at(imp.Pos()), "%s must be imported by its owning private engine only", target)
				}
			}
			if stage3EffectPackage(target) && !stage3BootstrapImport(file, target) && !stage3RecordEmbed(file, target) &&
				!(inAdapter && slices.Contains(adapter.effects, target)) {
				issues.add(s.at(imp.Pos()), "effect import %s bypasses its declared adapter", target)
			}
		}
	}
	for _, adapter := range stage3Adapters {
		dir := "ext/" + adapter.name
		if !s.hasPackage(dir) {
			issues.add(dir, "missing adapter owned by %s", adapter.owner)
		} else if !used[adapter.name] {
			issues.add(dir, "missing import from %s private engine", adapter.owner)
		}
	}
	return issues
}

// Root host composition-root bootstrap imports: process stdio/env/cwd/signal,
// build metadata, Ochazuke/Bubble Tea TUI shell wiring, and the built-in --smoke
// self-test harness. Subsystems remain strictly zero-exemption.
func stage3BootstrapImport(file stage3File, target string) bool {
	if path.Dir(file.name) != "." {
		return false
	}
	switch target {
	case "os":
		return slices.Contains([]string{"main.go", "app.go", "cli.go", "readers.go", "tutorial.go", "smoke.go"}, file.name)
	case "os/signal":
		return file.name == "cli.go"
	case "os/exec":
		return file.name == "smoke.go"
	case "runtime/debug":
		return file.name == "version.go"
	case "charm.land/bubbletea/v2", "ofam.dev/ochazuke/tea":
		return slices.Contains([]string{"app.go", "app_dispatch.go", "app_transport.go", "smoke.go", "tutorial.go"}, file.name)
	}
	return false
}

func stage3BootstrapSelector(file stage3File, target, name string) bool {
	if file.name == "smoke.go" || target == "runtime/debug" || target == "charm.land/bubbletea/v2" || target == "ofam.dev/ochazuke/tea" {
		return true
	}
	switch target {
	case "os":
		return slices.Contains([]string{"Args", "Stdin", "Stdout", "Stderr", "Exit", "Getenv", "UserHomeDir", "Getwd", "FileInfo", "ModeCharDevice", "Interrupt"}, name)
	case "os/signal":
		return name == "NotifyContext"
	}
	return false
}

// The host may supply compiler-embedded record bytes to the config adapter.
// This edge permits only the FS descriptor; typed checks forbid reading it
// from the host, so it does not grant a second config I/O route.
func stage3RecordEmbed(file stage3File, target string) bool {
	if target != "embed" || path.Dir(file.name) != "." {
		return false
	}
	for _, decl := range file.ast.Decls {
		gen, ok := decl.(*ast.GenDecl)
		if !ok || gen.Tok != token.VAR || gen.Doc == nil {
			continue
		}
		for _, comment := range gen.Doc.List {
			pattern, ok := strings.CutPrefix(comment.Text, "//go:embed ")
			if !ok {
				continue
			}
			paths := strings.Fields(pattern)
			if len(paths) != 0 && !slices.ContainsFunc(paths, func(p string) bool {
				return !strings.HasPrefix(p, "config/") && !strings.HasPrefix(p, "readers/")
			}) {
				return true
			}
		}
	}
	return false
}

func stage3EffectPackage(name string) bool {
	switch name {
	case "embed", "log", "log/slog", "plugin", "runtime/debug", "runtime/trace", "unsafe",
		"github.com/charmbracelet/x/term", "charm.land/bubbletea/v2", "ofam.dev/ochazuke/tea":
		return true
	}
	for _, root := range []string{"database", "net", "os", "syscall", "golang.org/x/sys", "golang.org/x/term", "github.com/creack/pty"} {
		if name == root || strings.HasPrefix(name, root+"/") {
			return true
		}
	}
	return false
}

func stage3FileEffect(obj types.Object) bool {
	if obj.Pkg().Path() != "io/fs" {
		return false
	}
	return slices.Contains([]string{"Open", "ReadDir", "ReadFile", "ReadLink", "WalkDir", "Glob", "Stat", "Lstat", "Sub"}, obj.Name())
}

func stage3EffectSelector(obj types.Object) bool {
	if obj == nil || obj.Pkg() == nil {
		return false
	}
	switch obj.Pkg().Path() {
	case "time":
		switch obj.Name() {
		case "Now", "Since", "Until", "Sleep", "After", "AfterFunc", "Tick", "NewTicker", "NewTimer", "Local", "LoadLocation", "Parse":
			return true
		}
	case "runtime":
		switch obj.Name() {
		case "GOOS", "GOARCH", "GOROOT", "Version", "NumCPU", "NumGoroutine", "GOMAXPROCS", "GC", "ReadMemStats", "SetFinalizer", "AddCleanup":
			return true
		}
	case "crypto/rand", "math/rand", "math/rand/v2":
		// Instance methods with caller-supplied deterministic sources are separate
		// objects. The package-level generators use ambient mutable state.
		if fn, ok := obj.(*types.Func); ok {
			return fn.Type().(*types.Signature).Recv() == nil &&
				!strings.HasPrefix(obj.Name(), "New")
		}
		return obj.Name() == "Reader"
	case "context":
		return strings.HasPrefix(obj.Name(), "WithTimeout") || strings.HasPrefix(obj.Name(), "WithDeadline")
	}
	return false
}

func TestSubsystemsCleanRoom(t *testing.T) {
	s := stage3Sources(t)
	s.report(t, s.cleanRoom(stage3Stdlib(t)))
	typed := stage3Types(t)
	s.report(t, typed.cleanRoom())
	s.report(t, typed.configIssues())
}

func (s *stage3Source) cleanRoom(stdlib map[string]bool) stage3Issues {
	var issues stage3Issues
	for _, file := range s.files {
		dir := path.Dir(file.name)
		peer, inPeer := stage3PeerNamed(strings.TrimPrefix(dir, "subsystems/"))
		adapter, inAdapter := stage3AdapterNamed(strings.TrimPrefix(dir, "ext/"))
		if strings.HasSuffix(file.name, "_modal.go") || strings.HasSuffix(file.name, "_renderer.go") {
			issues.add(file.name, "local modal or renderer implementation")
		}
		for _, imp := range file.ast.Imports {
			target := stage3Import(imp)
			local, isLocal := strings.CutPrefix(target, s.module+"/")
			switch {
			case target == s.module && dir != ".":
				issues.add(s.at(imp.Pos()), "dependency on the legacy root package")
			case !isLocal && !stdlib[target] &&
				!stage3FrameworkImport(dir, target) && !(inAdapter && slices.Contains(adapter.effects, target)):
				issues.add(s.at(imp.Pos()), "external dependency %s is outside the approved boundary", target)
			case !isLocal:
				continue
			case local == "subsystems/values":
				continue
			case strings.HasPrefix(local, "ext/"):
				// Independently verified by TestExtBoundary.
				continue
			case dir == "." || inPeer && slices.Contains(peer.peers, strings.TrimPrefix(local, "subsystems/")) &&
				strings.HasPrefix(local, "subsystems/"):
				if _, ok := stage3PeerNamed(strings.TrimPrefix(local, "subsystems/")); ok && strings.HasPrefix(local, "subsystems/") {
					continue
				}
				fallthrough
			default:
				issues.add(s.at(imp.Pos()), "dependency %s is outside the declared peer DAG", target)
			}
		}
		for _, decl := range file.ast.Decls {
			fn, ok := decl.(*ast.FuncDecl)
			if ok && stage3ParallelRenderer(fn.Name.Name) {
				issues.add(s.at(fn.Pos()), "parallel renderer %s", fn.Name.Name)
			}
		}
	}
	return issues
}

func stage3FrameworkImport(dir, target string) bool {
	switch dir {
	case ".":
		return target == "ofam.dev/oden" || target == "charm.land/bubbletea/v2" || strings.HasPrefix(target, "ofam.dev/ochazuke/")
	case "subsystems/catalog":
		// Configuration decoding and core spec values are framework schemas.
		// Filesystem access is independently required to pass through ext/config.
		return target == "ofam.dev/ochazuke/config" || target == "ofam.dev/ochazuke/core"
	case "subsystems/presentation", "subsystems/workspace":
		if dir == "subsystems/presentation" && (target == "ofam.dev/ochazuke/ui" || target == "ofam.dev/ochazuke/core") {
			return true
		}
		return target == "ofam.dev/ochazuke/traits" || strings.HasPrefix(target, "ofam.dev/ochazuke/traits/")
	}
	return false
}

func stage3ParallelRenderer(name string) bool {
	name = strings.ToLower(name)
	if !strings.Contains(name, "render") && !strings.Contains(name, "view") {
		return false
	}
	return strings.Contains(name, "legacy") || strings.Contains(name, "fallback") ||
		strings.Contains(name, "alternate") || strings.Contains(name, "classic")
}
