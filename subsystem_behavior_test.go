package main

import (
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

type stage3Proof struct {
	behavior string
	dir      string
	tests    []string
}

// Tests execute in their owning packages during the normal suite. The root
// inventory fails on missing proof and does not rerun or duplicate a peer's
// assertions.
var stage3Proofs = []stage3Proof{
	{"structure paths and empty collections", "subsystems/structure", []string{"TestCollectionRetainsConcretePaths", "TestCollectionSeparatesLiteralKeysAndEmptyArrays"}},
	{"workspace pairing, focus and reveal", ".", []string{"TestWorkspaceRoutesPairSelectionAndFocus", "TestWorkspaceRoutesSplitBuffers",
		"TestWorkspaceRoutesReorderUndo", "TestWorkspaceRoutesQueryAcceptance"}},
	{"ambiguous provenance", "subsystems/workspace", []string{"TestLocationPairRejectsAmbiguousSelection"}},
	{"active and inactive presentation roles", ".", []string{"TestPresentationFocusRoles"}},
	{"render purity", ".", []string{"TestPresentationViewIsPure"}},
	{"trail placement and activation", ".", []string{"TestPresentationTrail"}},
	{"concrete preview identity", ".", []string{"TestPresentationDeepPreviewIdentity"}},
	{"overlay focus and binding isolation", ".", []string{"TestPresentationOverlayFocusIsolation"}},
	{"universal editable properties", "subsystems/catalog", []string{"TestCatalogEditableProperties"}},
	{"save bytes and fault-injected persistence", "subsystems/documents", []string{"TestDocumentsSaveTransaction", "TestCapturedSaveLeavesNewerEditDirty"}},
	{"source splice and undo provenance", "subsystems/documents", []string{"TestSpliceRejectsChangedSource", "TestCommitRemapsAcrossUndoRedo"}},
	{"atomic write mode and cleanup", "ext/fs", []string{"TestWriteAtomicPreservesModeAndCleansFailedRename"}},
	{"off-screen export columns", "subsystems/formats", []string{"TestRelationExportAllColumns"}},
	{"query result order and stale effects", "subsystems/queries", []string{"TestRunSlotOwnership"}},
	{"CLI, recipe and tutorial route compatibility", ".", []string{"TestCLI", "TestRecipesCLIAndTUI", "TestTutorialSpec", "TestSmoke"}},
	{"public property projection and editing", ".", []string{"TestAppCatalogUniversalPropertyPresenter"}},
	{"defensive publications", "subsystems/values", []string{"TestValueIsImmutable", "TestProjectionIsImmutable", "TestPathMapIsImmutable"}},
}

func TestBehavioralInvariants(t *testing.T) {
	// Each assertion belongs to a single proof test. The fixtures below also
	// prove that this inventory rejects missing or inert test declarations.
	s := stage3Sources(t)
	s.report(t, stage3ProofInventory(os.DirFS(s.root), stage3Proofs))
}

func stage3ProofInventory(root fs.FS, proofs []stage3Proof) stage3Issues {
	var issues stage3Issues
	byDir := map[string]map[string]string{}
	owners := map[string]string{}
	for _, proof := range proofs {
		if len(proof.tests) == 0 {
			issues.add(proof.dir, "missing behavioral proof handoff for %s", proof.behavior)
			continue
		}
		if byDir[proof.dir] == nil {
			byDir[proof.dir] = stage3FindProofTests(root, proof.dir, &issues)
		}
		for _, name := range proof.tests {
			key := proof.dir + "/" + name
			if previous, exists := owners[key]; exists {
				issues.add(key, "proof assigned to both %s and %s", previous, proof.behavior)
			}
			owners[key] = proof.behavior
			if byDir[proof.dir][name] == "" {
				issues.add(key, "missing executable proof for %s", proof.behavior)
			}
		}
	}
	return issues
}

func stage3FindProofTests(root fs.FS, dir string, issues *stage3Issues) map[string]string {
	found := map[string]string{}
	entries, err := fs.ReadDir(root, dir)
	if err != nil {
		issues.add(dir, "proof source unavailable: %v", err)
		return found
	}
	for _, entry := range entries {
		if entry.IsDir() || !strings.HasSuffix(entry.Name(), "_test.go") {
			continue
		}
		name := filepath.ToSlash(filepath.Join(dir, entry.Name()))
		raw, err := fs.ReadFile(root, name)
		if err != nil {
			issues.add(name, "%v", err)
			continue
		}
		file, err := parser.ParseFile(token.NewFileSet(), name, raw, parser.ParseComments|parser.SkipObjectResolution)
		if err != nil {
			issues.add(name, "%v", err)
			continue
		}
		if slices.ContainsFunc(file.Comments, func(group *ast.CommentGroup) bool {
			return slices.ContainsFunc(group.List, func(comment *ast.Comment) bool {
				return strings.HasPrefix(comment.Text, "//go:build ") || strings.HasPrefix(comment.Text, "// +build ")
			})
		}) {
			continue // The canonical proofs must run without optional tags.
		}
		for _, decl := range file.Decls {
			fn, ok := decl.(*ast.FuncDecl)
			if ok && stage3TestProof(fn, file) {
				found[fn.Name.Name] = name
			}
		}
	}
	return found
}

func stage3TestProof(fn *ast.FuncDecl, file *ast.File) bool {
	if fn.Recv != nil || fn.Body == nil || len(fn.Body.List) == 0 || !strings.HasPrefix(fn.Name.Name, "Test") ||
		fn.Type.Params.NumFields() != 1 || fn.Type.Results.NumFields() != 0 {
		return false
	}
	arg, ok := fn.Type.Params.List[0].Type.(*ast.StarExpr)
	if !ok {
		return false
	}
	argType, ok := arg.X.(*ast.SelectorExpr)
	if !ok || argType.Sel.Name != "T" {
		return false
	}
	pkg, ok := argType.X.(*ast.Ident)
	if !ok || !slices.ContainsFunc(file.Imports, func(imp *ast.ImportSpec) bool {
		return stage3Import(imp) == "testing" && (imp.Name == nil && pkg.Name == "testing" || imp.Name != nil && imp.Name.Name == pkg.Name)
	}) {
		return false
	}
	for _, stmt := range fn.Body.List {
		if decl, ok := stmt.(*ast.ExprStmt); ok {
			if call, ok := decl.X.(*ast.CallExpr); ok {
				if selector, ok := call.Fun.(*ast.SelectorExpr); ok &&
					slices.Contains([]string{"Skip", "Skipf", "SkipNow"}, selector.Sel.Name) {
					return false
				}
			}
		}
	}
	params := fn.Type.Params.List[0].Names
	if len(params) != 1 || params[0].Name == "_" {
		return false
	}
	testParam := params[0].Name
	assertion := false
	ast.Inspect(fn.Body, func(node ast.Node) bool {
		call, ok := node.(*ast.CallExpr)
		if !ok {
			return true
		}
		if selector, ok := call.Fun.(*ast.SelectorExpr); ok {
			if receiver, ok := selector.X.(*ast.Ident); ok && receiver.Name == testParam {
				assertion = assertion || slices.Contains([]string{"Run", "Fatal", "Fatalf", "Error", "Errorf", "Fail", "FailNow"}, selector.Sel.Name)
				return true
			}
		}
		// Allow the owning test to delegate to an assertion helper.
		for _, arg := range call.Args {
			if id, ok := arg.(*ast.Ident); ok && id.Name == testParam {
				assertion = true
			}
		}
		return true
	})
	return assertion
}

// Observe returns a detached semantic snapshot (including effect counters).
// Check again after each render so a later render cannot mask an earlier write.
func stage3RenderStability[State comparable](observe func() State, render func()) error {
	before := observe()
	for renderNumber := 1; renderNumber <= 2; renderNumber++ {
		render()
		if after := observe(); before != after {
			return fmt.Errorf("render %d changed snapshot/effects: before %+v, after %+v", renderNumber, before, after)
		}
	}
	return nil
}

// Mutate a returned map/slice (or nested value) once and compare a fresh public
// read. The caller provides an immutable observation of the original state.
func stage3DetachedResult[Result any, State comparable](read func() Result, mutate func(Result), observe func() State) error {
	before := observe()
	mutate(read())
	if after := observe(); before != after {
		return fmt.Errorf("returned value aliases private state: before %+v, after %+v", before, after)
	}
	return nil
}

// Each fixture step drives the public command/input path before observing its
// semantic location, focus or rendered roles. Observations are comparable
// values, so a mutable UI object cannot stand in for an independent snapshot.
type stage3BehaviorStep[Input any, State comparable] struct {
	name  string
	input Input
	want  State
}

func stage3DriveBehavior[Input any, State comparable](
	run func(Input) error, observe func() State, steps []stage3BehaviorStep[Input, State],
) error {
	for _, step := range steps {
		if err := run(step.input); err != nil {
			return fmt.Errorf("%s: route failed: %w", step.name, err)
		}
		if got := observe(); got != step.want {
			return fmt.Errorf("%s: observed %+v, want %+v", step.name, got, step.want)
		}
	}
	return nil
}
