package main

import (
	"fmt"
	"go/token"
	"maps"
	"path"
	"reflect"
	"slices"
	"strings"
	"testing"
	"testing/fstest"
)

func stage3Fixture(t *testing.T, files map[string]string) *stage3Source {
	t.Helper()
	s := &stage3Source{module: "ofam.dev/o-json", fset: token.NewFileSet()}
	for _, file := range slices.Sorted(maps.Keys(files)) {
		if err := s.parse(file, []byte(files[file])); err != nil {
			t.Fatalf("fixture %s: %v", file, err)
		}
	}
	return s
}

func stage3TypedFixture(s *stage3Source) *stage3Typed {
	typed := &stage3Typed{s, map[string]*stage3Package{}, map[string]stage3PackageMeta{}, nil}
	for _, file := range s.files {
		key := s.importPath(path.Dir(file.name))
		meta := typed.metadata[key]
		meta.GoFiles = append(meta.GoFiles, path.Base(file.name))
		typed.metadata[key] = meta
	}
	for _, dir := range s.directories() {
		typed.load(s.importPath(dir))
	}
	return typed
}

func stage3ExpectIssues(t *testing.T, issues stage3Issues, wants ...string) {
	t.Helper()
	if len(issues) != len(wants) {
		t.Fatalf("got %d issues, want %d: %v", len(issues), len(wants), issues)
	}
	for _, want := range wants {
		if !slices.ContainsFunc(issues, func(issue string) bool { return strings.Contains(issue, want) }) {
			t.Errorf("missing %q in %v", want, issues)
		}
	}
}

func TestStage3GateFixtures(t *testing.T) {
	t.Run("physical layout and adapter ownership", func(t *testing.T) {
		files := map[string]string{"subsystems/values/value.go": "package values"}
		for _, peer := range stage3Peers {
			files["subsystems/"+peer.name+"/"+peer.name+".go"] = "package " + peer.name
			if peer.named {
				files["subsystems/"+peer.name+"/named.go"] = "package " + peer.name
			}
		}
		for _, adapter := range stage3Adapters {
			files["ext/"+adapter.name+"/"+adapter.name+".go"] = "package " + adapter.name
			engine := "subsystems/" + adapter.owner + "/engine.go"
			if files[engine] == "" {
				files[engine] = "package " + adapter.owner + "\n"
			}
			files[engine] += fmt.Sprintf("import %q\n", "ofam.dev/o-json/ext/"+adapter.name)
		}
		valid := stage3Fixture(t, files)
		stage3ExpectIssues(t, valid.layout())
		stage3ExpectIssues(t, valid.extBoundary())
		stage3ExpectIssues(t, valid.cleanRoom(nil))
		files["subsystems/workspace/location.go"] = `package workspace
import _ "ofam.dev/o-json/ext/terminal"
import _ "net/http"
import _ "ofam.dev/o-json/subsystems/presentation/internal"
`
		files["subsystems/queries/nested/legacy.go"] = "package nested; type QueryFacade struct{}"
		delete(files, "subsystems/presentation/presentation.go")
		files["subsystems/formats/named.go"] = "package formats"
		bad := stage3Fixture(t, files)
		stage3ExpectIssues(t, bad.layout(), "missing canonical peer file", "unknown or nested", "retired Facade", "stateless peer must place mirrors")
		stage3ExpectIssues(t, bad.extBoundary(), "owning private engine only", "net/http bypasses")
		stage3ExpectIssues(t, bad.cleanRoom(map[string]bool{"net/http": true}), "presentation/internal is outside")
		edges := bad.edges()
		if !slices.IsSortedFunc(edges, func(a, b stage3Edge) int {
			return strings.Compare(a.from+" "+a.to, b.from+" "+b.to)
		}) {
			t.Fatalf("unsorted graph: %v", edges)
		}
	})

	t.Run("embedded records are host inputs", func(t *testing.T) {
		s := stage3Fixture(t, map[string]string{
			"source.go": `package main
import "embed"
//go:embed config/*.json readers/*.json
var records embed.FS
`,
			"other.go": `package main
import "embed"
//go:embed state/*
var state embed.FS
`,
		})
		if stage3RecordEmbed(s.files[0], "embed") || !stage3RecordEmbed(s.files[1], "embed") {
			t.Fatal("record embed edge must distinguish shipped data and runtime state")
		}
	})
	t.Run("values reject non-stdlib and package state", func(t *testing.T) {
		s := stage3Fixture(t, map[string]string{"subsystems/values/value.go": `package values
import (
  _ "encoding/json"
  _ "net/http"
  _ "ofam.dev/o-json/subsystems/documents"
)
var state = map[string]int{}
var _ interface{ IsValue() } = (*Value)(nil)
type Value struct{}
func (*Value) IsValue() {}
`})
		stage3ExpectIssues(t, s.valuesPure(map[string]bool{"encoding/json": true, "net/http": true}),
			"cannot import net/http", "cannot import ofam.dev/o-json", "mutable state or initializer state")
	})

	t.Run("field identity through aliases and embeddings", func(t *testing.T) {
		s := stage3Fixture(t, map[string]string{
			"subsystems/values/value.go": `package values
type Ref struct{ ID string }
type Sealed[T any] struct{ data T }
type alias = Sealed[int]
type wrapped struct{ alias }
type other struct{ data int }
func (s Sealed[T]) self(o *Sealed[T]) { s.data = o.data }
func (s *Sealed[T]) promoted(o wrapped) T { return any(o.data).(T) }
func (o other) read(a *alias, ref Ref) string { a.data = o.data; return ref.ID }
`,
			"subsystems/structure/structure.go": `package structure
import v "ofam.dev/o-json/subsystems/values"
type Alias = v.Ref
func accepted(a Alias) string { return a.ID }
`,
		})
		typed := stage3TypedFixture(s)
		stage3ExpectIssues(t, typed.crossTypeFields(), "Sealed.promoted selects field data", "other.read selects field data")
		stage3ExpectIssues(t, typed.aggregates())
		bad := stage3TypedFixture(stage3Fixture(t, map[string]string{"subsystems/values/value.go": `package values
type NotAnExemptionInput struct{ Public string }
func Exposed() struct{ Name string } { return struct{ Name string }{} }
`}))
		stage3ExpectIssues(t, bad.aggregates(), "NotAnExemptionInput exposes field Public", "anonymous result exposes field Name")
	})

	t.Run("private engine and ports cannot escape via alias or result", func(t *testing.T) {
		s := stage3TypedFixture(stage3Fixture(t, map[string]string{"subsystems/queries/engine.go": `package queries
type engine struct{}
type enginePorts struct{ External int }
type Engine = engine
func NewEngine() map[string][]*engine { return nil }
`}))
		stage3ExpectIssues(t, s.sealedEngines(), "enginePorts exposes field External", "Engine must be a private defined type",
			"Engine aliases private engine", "NewEngine publishes private engine")
	})

	t.Run("stateless mirror and named default shorthand", stage3EntryFixtures)
	t.Run("nested literal complexity is scored independently", func(t *testing.T) {
		branches := strings.Repeat("if v { return }\n", 12)
		s := stage3Fixture(t, map[string]string{"subsystems/queries/logic.go": "package queries\n" +
			"func outer(v bool) { if v { return }; _ = func() { " + branches +
			"_ = func(){ if v { return } } } }"})
		issues := s.complexity()
		stage3ExpectIssues(t, issues, "function literal complexity 13 exceeds 12")
		if strings.Contains(issues[0], "outer complexity") {
			t.Fatal(issues)
		}
		scored := stage3Fixture(t, map[string]string{"subsystems/queries/logic.go": `package queries
func mixed(c chan int, v bool) {
  if v && v || v {}
  for range c {}
  for v { break }
  switch { case v: case !v: default: }
  select { case <-c: case c <- 0: default: }
  if v && v {}
  if v || v {}
}
`})
		stage3ExpectIssues(t, scored.complexity(), "mixed complexity 14 exceeds 12")
	})

	t.Run("JSON constitutional and reference guards", stage3JSONFixtures)
	t.Run("proof inventory and mutation harness", stage3BehaviorFixtures)
}

func stage3EntryFixtures(t *testing.T) {
	files := map[string]string{
		"subsystems/values/named.go": `package values
type Named[T any] struct{}
func (*Named[T]) Register(string,T) error { return nil }
func (*Named[T]) Get(string) (v T, ok bool) { return }
func (*Named[T]) Remove(string) (v T, ok bool) { return }
func (*Named[T]) Keys() []string { return nil }
`,
		"subsystems/structure/structure.go": `package structure
type Structure struct{}
type StructureInput struct{}
type CollectionInput struct{}
type ShapeIndex struct{}
type MatchSet struct{}
type Collection struct{}
func NewShapeIndex(StructureInput) ShapeIndex { return ShapeIndex{} }
func (s ShapeIndex) Build() ShapeIndex { return s }
func NewCollection(CollectionInput) Collection { return Collection{} }
func (Collection) Matches() MatchSet { return MatchSet{} }
func New() Structure { return Structure{} }
func (Structure) Index(input StructureInput) ShapeIndex { return Index(input) }
func (Structure) Collect(input CollectionInput) MatchSet { return Collect(input) }
`,
		"subsystems/structure/mirrors.go": `package structure
func Index(input StructureInput) ShapeIndex { return NewShapeIndex(input).Build() }
func Collect(input CollectionInput) MatchSet { return NewCollection(input).Matches() }
`,
		"subsystems/catalog/catalog.go": `package catalog
type Catalog struct{ engine engine }
type Dependencies struct{}
type engine struct{}
func (engine) Load(input int) int { return input }
func (engine) Resolve(input int) int { return input }
func (engine) Apply(input int) int { return input }
func New(Dependencies) *Catalog { return &Catalog{} }
func (c *Catalog) Load(input int) int { return c.engine.Load(input) }
func (c *Catalog) Resolve(input int) int { return c.engine.Resolve(input) }
func (c *Catalog) Apply(input int) int { return c.engine.Apply(input) }
`,
		"subsystems/catalog/named.go": `package catalog
import v "ofam.dev/o-json/subsystems/values"
var named v.Named[*Catalog]
func Register(name string, instance *Catalog) error { return named.Register(name, instance) }
func Get(name string) (*Catalog, bool) { return named.Get(name) }
func Remove(name string) (*Catalog, bool) { return named.Remove(name) }
func Keys() []string { return named.Keys() }
func Load(input int) int { return defaultEntry().Load(input) }
func Resolve(input int) int { return defaultEntry().Resolve(input) }
func Apply(input int) int { return defaultEntry().Apply(input) }
func defaultEntry() *Catalog { c, _ := Get("default"); return c }
`,
	}
	check := func() stage3Issues {
		t.Helper()
		s := stage3TypedFixture(stage3Fixture(t, files))
		var issues stage3Issues
		for _, name := range []string{"structure", "catalog"} {
			peer, _ := stage3PeerNamed(name)
			s.checkEntry(&issues, peer)
		}
		return issues
	}
	stage3ExpectIssues(t, check())
	files["subsystems/structure/structure.go"] = strings.Replace(files["subsystems/structure/structure.go"], "type Structure struct{}", "type Structure struct{ hidden int }", 1)
	files["subsystems/structure/mirrors.go"] = strings.Replace(files["subsystems/structure/mirrors.go"], "NewCollection(input).Matches()", "NewCollection(CollectionInput{}).Matches()", 1)
	files["subsystems/catalog/named.go"] = strings.Replace(files["subsystems/catalog/named.go"], `Get("default")`, `Get("other")`, 1)
	stage3ExpectIssues(t, check(), "stateless entry must hold zero", "Collect must be a one-line", "must resolve the literal default")
}

func stage3JSONFixtures(t *testing.T) {
	check := func(raw string) stage3Issues {
		t.Helper()
		doc, err := stage3DecodeJSON([]byte(raw))
		if err != nil {
			t.Fatal(err)
		}
		return stage3CheckJSON([]stage3JSON{{"modes.json", doc}}, map[string]bool{"page.prev": true, "page.next": true})
	}
	stage3ExpectIssues(t, check(`[
		{"kind":"mode","id":"normal"},
		{"kind":"mode","id":"dialog","overlay":true},
		{"kind":"page","id":"form","placement":"overlay","mode":"dialog"},
		{"kind":"binding","id":"page-prev","keys":["["],"command":"page.prev","mode":"normal","when":"!facts.filtering"},
		{"kind":"binding","id":"text","keys":["alt+["],"command":"page.next","mode":"normal","when":"facts.column"}
	]`))
	stage3ExpectIssues(t, check(`[
		{"kind":"mode","id":"normal"},
		{"kind":"mode","id":"inherited","base":"normal"},
		{"kind":"mode","id":"dialog","overlay":true,"base":"inherited"},
		{"kind":"alias","id":"ordinary","target":"facts.readOnly"},
		{"kind":"alias","id":"identity","target":"id"},
		{"kind":"binding","id":"a","when":"!(facts [\"ordinary\"])","keys":["g","]"],"mode":"normal","command":"page.next"},
		{"kind":"page","id":"edit","placement":"overlay","mode":"dialog","omit":["identity"]},
		{"kind":"verb","id":"loop","steps":[{"command":"loop"}]},
		{"kind":"cli","id":"test","action":"not-installed"},
		{"kind":"property","id":"FormHidden"}
	]`), "inherits normal through inherited", "negative guard", "exclusively to page.next", "property data exclusion",
		"cyclic definition", "unresolved or invalid reference atom:not-installed", "encodes hidden")
	if _, err := stage3DecodeJSON([]byte(`{"base":"normal","base":"isolated"}`)); err == nil {
		t.Fatal("duplicate key concealed a property")
	}
}

func stage3BehaviorFixtures(t *testing.T) {
	files := fstest.MapFS{
		"view/view_test.go":  {Data: []byte("package view\nimport \"testing\"\nfunc TestRender(t *testing.T) { if 1 != 1 { t.Fatal(\"rendering\") } }")},
		"view/inert_test.go": {Data: []byte("package view\nimport \"testing\"\nfunc TestInert(t *testing.T) { t.Skip(\"pending\") }")},
	}
	stage3ExpectIssues(t, stage3ProofInventory(files, []stage3Proof{{"render", "view", []string{"TestRender"}}}))
	stage3ExpectIssues(t, stage3ProofInventory(files, []stage3Proof{{"render", "view", []string{"TestInert"}}}), "missing executable proof")

	type frame struct{ focus, path, role string }
	active := frame{"structure", "$.rows[1]", "selected.inactive"}
	want := []stage3BehaviorStep[string, frame]{
		{"focus data", "data", frame{"data", "$.rows[1]", "selected.inactive"}},
		{"return to structure", "structure", frame{"structure", "$.rows[1]", "selected.inactive"}},
	}
	route := func(focus string) error { active.focus = focus; return nil }
	observe := func() frame { return active }
	if err := stage3DriveBehavior(route, observe, want); err != nil {
		t.Fatal(err)
	}
	misroute := func(focus string) error { active.focus, active.path = focus, "$.rows[0]"; return nil }
	if err := stage3DriveBehavior(misroute, observe, want); err == nil {
		t.Fatal("redirected path escaped the behavioral harness")
	}

	type state struct{ focus, effects int }
	observed := state{focus: 2}
	read := func() state { return observed }
	if err := stage3RenderStability(read, func() {}); err != nil {
		t.Fatal(err)
	}
	if err := stage3RenderStability(read, func() { observed.effects++ }); err == nil {
		t.Fatal("render effect escaped")
	}
	values := map[string]int{"id": 7}
	change := func(value map[string]int) { value["id"]++ }
	digest := func() int { return values["id"] }
	if err := stage3DetachedResult(func() map[string]int { return maps.Clone(values) }, change, digest); err != nil {
		t.Fatal(err)
	}
	if err := stage3DetachedResult(func() map[string]int { return values }, change, digest); err == nil {
		t.Fatal("returned map alias escaped")
	}
}

func TestStage3GateDeterminism(t *testing.T) {
	files := map[string]string{
		"subsystems/structure/a.go": "package structure; type hidden struct{ value int }; func bad(h hidden) int { return h.value }",
		"subsystems/structure/z.go": "package structure; func worse(h hidden) int { return h.value }",
	}
	first := stage3TypedFixture(stage3Fixture(t, files)).crossTypeFields()
	second := stage3TypedFixture(stage3Fixture(t, files)).crossTypeFields()
	stage3ExpectIssues(t, first, "bad selects field value", "worse selects field value")
	if !reflect.DeepEqual(first, second) {
		t.Fatalf("nondeterministic issues: %v vs %v", first, second)
	}
	for _, issue := range first {
		if !strings.Contains(issue, ".go:1:") {
			t.Fatalf("missing exact physical location: %s", issue)
		}
	}
}
