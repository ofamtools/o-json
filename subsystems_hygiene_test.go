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

// Only these flat input/coordinate descriptors may expose fields. Names are
// qualified by declaring package; aliases do not grant the exemption.
var stage3Descriptors = map[string][]string{
	"ext/jq":       {"Invocation"},
	"ext/terminal": {"Capture"},
	"subsystems/values": {
		"Ref", "Size", "ProjectionInput", "PairScope", "SelectionEvent", "PairData",
		"DefinitionData", "DocumentData", "QueryOutcome", "SnapshotData",
		"SegmentInput", "ValueInput", "Field", "ScalarInput", "RowInput",
		"DiagnosticData", "JSONCodec", "QuerySlot", "Step", "RegionData", "PathRemap",
		"RelationData", "ColumnInput", "RelationRowInput", "CellInput", "ChangeInput", "PathMapping",
		"Source", "DocumentAction", "DecodeInput", "EncodeInput", "TransformInput",
		"RelationInput", "QueryInput", "RecipeInput", "ReaderInput", "ConfigSource",
		"DefinitionChange", "Input", "Launch", "SessionSeed", "PaneAssignment", "Register",
	},
	"subsystems/catalog":   {"Dependencies", "ConfigSource", "DefinitionChange", "DefinitionLayer"},
	"subsystems/documents": {"Dependencies", "DocumentAction", "Source", "Edit", "EmbeddedOptions", "RecordInput", "ScanOptions", "SourceText", "SaveInput", "EmbeddedEdit"},
	"subsystems/formats":   {"DecodeInput", "EncodeInput"},
	"subsystems/queries":   {"Dependencies", "QueryInput", "RecipeInput", "QuerySlot"},
	"subsystems/readers": {"Definition", "ReaderAdapter", "ReaderMatchRule", "ReaderEmitRule", "ReaderToggle",
		"ReaderStyleHint", "ReaderTimelineStyle", "ReaderState", "ReaderInput", "EntryData"},
	"subsystems/presentation": {"ProjectionInput", "SelectionInput", "PropertyValue"},
	"subsystems/structure":    {"CollectionInput", "StructureInput"},
	"subsystems/transforms":   {"RelationInput", "TransformInput"},
	"subsystems/workspace":    {"Dependencies", "Input", "Launch", "PaneAssignment", "SessionSeed", "SourceChange", "Capture", "Clipboard", "PaneFrame"},
}

func (s *stage3Source) descriptor(named *types.Named) bool {
	if named == nil || named.Obj().Pkg() == nil {
		return false
	}
	dir, local := strings.CutPrefix(named.Obj().Pkg().Path(), s.module+"/")
	return local && slices.Contains(stage3Descriptors[dir], named.Obj().Name())
}

// Framework values cross the typed projector boundary through their public API.
// These descriptors are external input shapes used to construct a ViewNode.
func stage3FrameworkDescriptor(named *types.Named) bool {
	if named == nil || named.Obj().Pkg() == nil {
		return false
	}
	switch named.Obj().Pkg().Path() {
	case "ofam.dev/ochazuke/ui":
		return slices.Contains([]string{"ActionHint", "Crumb", "Size", "ViewNode"}, named.Obj().Name())
	case "ofam.dev/ochazuke/core":
		return slices.Contains([]string{"Binding", "Command", "CommandSpec", "Layer", "Mode", "ParamSpec", "Ref"}, named.Obj().Name())
	case "ofam.dev/ochazuke/config":
		return named.Obj().Name() == "BindingDiagnostic"
	}
	return false
}

func stage3Named(t types.Type) *types.Named {
	t = types.Unalias(t)
	if ptr, ok := t.(*types.Pointer); ok {
		t = types.Unalias(ptr.Elem())
	}
	named, _ := t.(*types.Named)
	return named
}

func stage3Struct(t types.Type) *types.Struct {
	t = types.Unalias(t)
	if ptr, ok := t.(*types.Pointer); ok {
		t = types.Unalias(ptr.Elem())
	}
	strct, _ := t.Underlying().(*types.Struct)
	return strct
}

func (s *stage3Typed) eachPackage(run func(dir string, p *stage3Package)) {
	for _, dir := range s.directories() {
		if p := s.packages[s.importPath(dir)]; p != nil {
			run(dir, p)
		}
	}
}

func TestNoCrossTypeFieldAccess(t *testing.T) {
	s := stage3Types(t)
	s.report(t, s.crossTypeFields())
}

// Follow the selection path through embedded members to recover the declaring
// named type, even for generic instantiations, aliases and promoted fields.
func stage3FieldOwner(sel *types.Selection) (*types.Named, *types.Var) {
	current := sel.Recv()
	for i, index := range sel.Index() {
		fields := stage3Struct(current)
		if fields == nil || index >= fields.NumFields() {
			return nil, nil
		}
		field := fields.Field(index)
		if i == len(sel.Index())-1 {
			return stage3Named(current), field
		}
		current = field.Type()
	}
	return nil, nil
}

func (s *stage3Typed) crossTypeFields() stage3Issues {
	var issues stage3Issues
	s.eachPackage(func(dir string, p *stage3Package) {
		issues = append(issues, p.issues...)
		for _, file := range p.files {
			for _, decl := range file.ast.Decls {
				var caller *types.Named
				label := "package scope"
				if fn, ok := decl.(*ast.FuncDecl); ok {
					label = fn.Name.Name
					if obj, ok := p.info.Defs[fn.Name].(*types.Func); ok {
						if recv := obj.Type().(*types.Signature).Recv(); recv != nil {
							caller = stage3Named(recv.Type())
							if caller != nil {
								label = caller.Obj().Name() + "." + label
							}
						}
					}
				}
				ast.Inspect(decl, func(node ast.Node) bool {
					expr, ok := node.(*ast.SelectorExpr)
					if !ok {
						return true
					}
					sel := p.info.Selections[expr]
					if sel == nil || sel.Kind() != types.FieldVal {
						return true
					}
					owner, field := stage3FieldOwner(sel)
					if field == nil || field != sel.Obj() {
						issues.add(s.at(expr.Sel.Pos()), "%s: unresolved field identity for %s", label, expr.Sel.Name)
						return true
					}
					receiver := stage3Named(sel.Recv())
					if s.descriptor(owner) || stage3FrameworkDescriptor(owner) {
						return true
					}
					if caller != nil && owner != nil && receiver != nil &&
						types.Identical(caller.Origin(), owner.Origin()) && types.Identical(caller.Origin(), receiver.Origin()) {
						return true
					}
					// The contract governs subsystem state and the framework
					// value boundary. Stdlib fields are governed by their APIs.
					if owner != nil && owner.Obj().Pkg() != nil {
						packagePath := owner.Obj().Pkg().Path()
						internal := strings.HasPrefix(packagePath, s.module+"/subsystems/") || strings.HasPrefix(packagePath, s.module+"/ext/")
						framework := strings.HasPrefix(dir, "subsystems/") && strings.HasPrefix(packagePath, "ofam.dev/ochazuke/")
						if !internal && !framework {
							return true
						}
					}
					if owner == nil && !strings.HasPrefix(dir, "subsystems/") && !strings.HasPrefix(dir, "ext/") {
						return true
					}
					issues.add(s.at(expr.Sel.Pos()), "%s selects field %s of %s through %s", label, field.Name(),
						types.TypeString(ownerType(owner, sel.Recv()), stage3Qualifier),
						types.TypeString(sel.Recv(), stage3Qualifier))
					return true
				})
			}
		}
	})
	return issues
}

func ownerType(named *types.Named, fallback types.Type) types.Type {
	if named != nil {
		return named
	}
	return fallback
}

func stage3Qualifier(pkg *types.Package) string { return pkg.Path() }

func TestStatefulAggregatesEncapsulated(t *testing.T) {
	s := stage3Types(t)
	s.report(t, s.aggregates())
}

func (s *stage3Typed) aggregates() stage3Issues {
	var issues stage3Issues
	s.eachPackage(func(dir string, p *stage3Package) {
		if !strings.HasPrefix(dir, "subsystems/") && !strings.HasPrefix(dir, "ext/") {
			return
		}
		issues = append(issues, p.issues...)
		for _, file := range p.files {
			ast.Inspect(file.ast, func(node ast.Node) bool {
				switch n := node.(type) {
				case *ast.TypeSpec:
					obj, ok := p.info.Defs[n.Name].(*types.TypeName)
					if !ok || obj.IsAlias() {
						break
					}
					if s.descriptor(stage3Named(obj.Type())) {
						if fields := stage3Struct(obj.Type()); fields != nil {
							for field := range fields.Fields() {
								if field.Embedded() {
									issues.add(s.at(field.Pos()), "descriptor %s embeds %s instead of declaring flat fields", obj.Name(), field.Name())
								}
							}
						}
						break
					}
					s.checkFields(&issues, obj.Name(), obj.Type(), n.Pos())
				case *ast.FuncDecl:
					if obj, ok := p.info.Defs[n.Name].(*types.Func); ok && obj.Exported() {
						for result := range obj.Type().(*types.Signature).Results().Variables() {
							s.checkResultFields(&issues, result.Type(), result.Pos())
						}
					}
				}
				return true
			})
		}
	})
	return issues
}

func (s *stage3Typed) checkFields(issues *stage3Issues, label string, typ types.Type, fallback token.Pos) {
	fields := stage3Struct(typ)
	if fields == nil {
		return
	}
	for field := range fields.Fields() {
		if !field.Exported() {
			continue
		}
		pos := field.Pos()
		if !pos.IsValid() {
			pos = fallback
		}
		issues.add(s.at(pos), "%s exposes field %s", label, field.Name())
	}
}

func (s *stage3Typed) checkResultFields(issues *stage3Issues, typ types.Type, pos token.Pos) {
	stage3WalkContainers(typ, func(t types.Type) {
		named := stage3Named(t)
		if named == nil {
			s.checkFields(issues, "anonymous result", t, pos)
		} else if named.Obj().Pkg() != nil && strings.HasPrefix(named.Obj().Pkg().Path(), s.module+"/") &&
			!s.descriptor(named) {
			s.checkFields(issues, named.Obj().Name(), t, pos)
		}
	})
}

// Walk transport types without inspecting named state, which is owned by its
// own declaration. Used to validate what can escape an exported signature.
func stage3WalkContainers(t types.Type, visit func(types.Type)) {
	seen := map[types.Type]bool{}
	var walk func(types.Type)
	walk = func(t types.Type) {
		t = types.Unalias(t)
		if seen[t] {
			return
		}
		seen[t] = true
		visit(t)
		if named, ok := t.(*types.Named); ok {
			for i := range named.TypeArgs().Len() {
				walk(named.TypeArgs().At(i))
			}
			switch named.Underlying().(type) {
			case *types.Slice, *types.Array, *types.Map, *types.Chan, *types.Signature:
				walk(named.Underlying())
			}
		}
		switch v := t.(type) {
		case *types.Pointer:
			walk(v.Elem())
		case *types.Slice:
			walk(v.Elem())
		case *types.Array:
			walk(v.Elem())
		case *types.Map:
			walk(v.Key())
			walk(v.Elem())
		case *types.Chan:
			walk(v.Elem())
		case *types.Signature:
			for param := range v.Params().Variables() {
				walk(param.Type())
			}
			for result := range v.Results().Variables() {
				walk(result.Type())
			}
		}
	}
	walk(t)
}

func TestEnginesSealed(t *testing.T) {
	s := stage3Types(t)
	s.report(t, s.sealedEngines())
}

func (s *stage3Typed) sealedEngines() stage3Issues {
	var issues stage3Issues
	s.eachPackage(func(dir string, p *stage3Package) {
		if !strings.HasPrefix(dir, "subsystems/") || p.pkg == nil {
			return
		}
		issues = append(issues, p.issues...)
		engineIdentities := map[*types.Named]bool{}
		for _, name := range p.pkg.Scope().Names() {
			obj, ok := p.pkg.Scope().Lookup(name).(*types.TypeName)
			if !ok || !strings.EqualFold(name, "engine") && !strings.EqualFold(name, "enginePorts") {
				continue
			}
			named := stage3Named(obj.Type())
			if named == nil || obj.IsAlias() || name != "engine" && name != "enginePorts" {
				issues.add(s.at(obj.Pos()), "engine/port %s must be a private defined type", name)
			}
			if named != nil {
				engineIdentities[named.Origin()] = true
			}
			fields := stage3Struct(obj.Type())
			if fields == nil {
				issues.add(s.at(obj.Pos()), "%s must be a sealed struct", name)
			}
			s.checkFields(&issues, name, obj.Type(), obj.Pos())
		}
		for _, file := range p.files {
			for _, decl := range file.ast.Decls {
				fn, ok := decl.(*ast.FuncDecl)
				if !ok || !fn.Name.IsExported() {
					continue
				}
				obj, ok := p.info.Defs[fn.Name].(*types.Func)
				if !ok {
					continue
				}
				sig := obj.Type().(*types.Signature)
				if sig.Recv() != nil {
					recv := stage3Named(sig.Recv().Type())
					if recv != nil && !recv.Obj().Exported() {
						continue
					}
				}
				published := map[*types.Named]bool{}
				stage3WalkContainers(sig, func(t types.Type) {
					if named := stage3Named(t); named != nil && engineIdentities[named.Origin()] && !published[named.Origin()] {
						published[named.Origin()] = true
						issues.add(s.at(fn.Pos()), "%s publishes private %s in its signature", fn.Name, named.Obj().Name())
					}
				})
			}
		}
		for _, name := range p.pkg.Scope().Names() {
			obj, ok := p.pkg.Scope().Lookup(name).(*types.TypeName)
			if !ok || !obj.Exported() || !obj.IsAlias() {
				continue
			}
			if named := stage3Named(obj.Type()); named != nil && engineIdentities[named.Origin()] {
				issues.add(s.at(obj.Pos()), "%s aliases private %s", name, named.Obj().Name())
			}
		}
	})
	return issues
}

func TestSubsystemsMaxComplexity(t *testing.T) {
	s := stage3Sources(t)
	s.report(t, s.complexity())
}

func (s *stage3Source) complexity() stage3Issues {
	var issues stage3Issues
	for _, file := range s.files {
		if !strings.HasPrefix(file.name, "subsystems/") {
			continue
		}
		ast.Inspect(file.ast, func(node ast.Node) bool {
			switch n := node.(type) {
			case *ast.FuncDecl:
				if n.Body != nil {
					s.scoreComplexity(&issues, n, n.Body, n.Name.Name)
				}
			case *ast.FuncLit:
				s.scoreComplexity(&issues, n, n.Body, "function literal")
			}
			return true
		})
	}
	return issues
}

func (s *stage3Source) scoreComplexity(issues *stage3Issues, fn ast.Node, body *ast.BlockStmt, name string) {
	score := 1
	ast.Inspect(body, func(node ast.Node) bool {
		switch n := node.(type) {
		case *ast.FuncLit:
			return false
		case *ast.IfStmt, *ast.ForStmt, *ast.RangeStmt:
			score++
		case *ast.CaseClause:
			if len(n.List) != 0 {
				score++
			}
		case *ast.CommClause:
			if n.Comm != nil {
				score++
			}
		case *ast.BinaryExpr:
			if n.Op == token.LAND || n.Op == token.LOR {
				score++
			}
		}
		return true
	})
	if score > 12 {
		issues.add(s.at(fn.Pos()), "%s complexity %d exceeds 12", name, score)
	}
}

func TestNoGodFiles(t *testing.T) {
	s := stage3Sources(t)
	var issues stage3Issues
	for _, file := range s.files {
		count := s.fset.File(file.ast.Pos()).LineCount()
		if count >= 1000 {
			issues.add(file.name, "%d physical lines, must be below 1000", count)
		}
	}
	s.report(t, issues)
}

func stage3LiteralString(expr ast.Expr, value string) bool {
	lit, ok := ast.Unparen(expr).(*ast.BasicLit)
	if !ok || lit.Kind != token.STRING {
		return false
	}
	actual, err := strconv.Unquote(lit.Value)
	return err == nil && actual == value
}

func stage3DelegateLines(s *stage3Source, body *ast.BlockStmt) int {
	// Positions are already from the exact source. Only the occupied lines
	// of each statement contribute; comments and blank lines between them
	// cannot inflate the delegation length.
	lines := map[int]bool{}
	ast.Inspect(body, func(n ast.Node) bool {
		switch n.(type) {
		case *ast.Ident, *ast.BasicLit, *ast.ReturnStmt, *ast.AssignStmt:
			lines[s.fset.PositionFor(n.Pos(), false).Line] = true
		}
		return true
	})
	return len(lines)
}

func TestEntryPointPurity(t *testing.T) {
	s := stage3Types(t)
	s.report(t, s.entries())
}

func (s *stage3Typed) entries() stage3Issues {
	var issues stage3Issues
	for _, peer := range stage3Peers {
		s.checkEntry(&issues, peer)
	}
	return issues
}

func (s *stage3Typed) checkEntry(issues *stage3Issues, peer stage3Peer) {
	dir := "subsystems/" + peer.name
	p := s.packages[s.importPath(dir)]
	if p == nil || p.pkg == nil {
		issues.add(dir, "missing typed entry %s", peer.entry)
		if p != nil {
			*issues = append(*issues, p.issues...)
		}
		return
	}
	*issues = append(*issues, p.issues...)
	decl, ok := p.pkg.Scope().Lookup(peer.entry).(*types.TypeName)
	if !ok || decl.IsAlias() || stage3Struct(decl.Type()) == nil {
		issues.add(dir, "%s must be a defined entry struct", peer.entry)
		return
	}
	if pos := s.fset.PositionFor(decl.Pos(), false); pos.Filename != dir+"/"+peer.name+".go" {
		issues.add(s.at(decl.Pos()), "%s belongs in %s.go", peer.entry, peer.name)
	}
	s.checkFields(issues, peer.entry, decl.Type(), decl.Pos())
	if !peer.named && stage3Struct(decl.Type()).NumFields() != 0 {
		issues.add(s.at(decl.Pos()), "%s stateless entry must hold zero instance state", peer.entry)
	}
	methods := types.NewMethodSet(types.NewPointer(decl.Type()))
	if methods.Len() != len(peer.verbs) {
		issues.add(s.at(decl.Pos()), "%s must expose exactly its %d lifecycle methods, got %d", peer.entry, len(peer.verbs), methods.Len())
	}
	fns := stage3Functions(p)
	s.checkEntryConstructor(issues, p, peer, decl, fns)
	for _, verb := range peer.verbs {
		s.checkEntryVerb(issues, p, peer, verb, methods, fns)
	}
	s.checkNamedCatalog(issues, p, peer, decl, fns)
}

func stage3Functions(p *stage3Package) map[*types.Func]*ast.FuncDecl {
	fns := map[*types.Func]*ast.FuncDecl{}
	for _, file := range p.files {
		for _, decl := range file.ast.Decls {
			if fn, ok := decl.(*ast.FuncDecl); ok {
				if obj, ok := p.info.Defs[fn.Name].(*types.Func); ok {
					fns[obj] = fn
				}
			}
		}
	}
	return fns
}

func (s *stage3Typed) checkEntryConstructor(issues *stage3Issues, p *stage3Package, peer stage3Peer, entry *types.TypeName, fns map[*types.Func]*ast.FuncDecl) {
	newFn, ok := p.pkg.Scope().Lookup("New").(*types.Func)
	if !ok {
		issues.add(s.at(entry.Pos()), "%s has no New constructor", peer.entry)
		return
	}
	sig := newFn.Type().(*types.Signature)
	want := entry.Type()
	if peer.named {
		want = types.NewPointer(want)
	}
	paramOK := sig.Params().Len() == 0
	if peer.named && sig.Params().Len() == 1 {
		arg := stage3Named(sig.Params().At(0).Type())
		paramOK = arg != nil && arg.Obj().Pkg() == p.pkg && arg.Obj().Name() == "Dependencies"
	}
	if !paramOK || sig.Results().Len() != 1 || !types.Identical(sig.Results().At(0).Type(), want) ||
		fns[newFn] == nil || path.Base(s.fset.PositionFor(newFn.Pos(), false).Filename) != peer.name+".go" {
		issues.add(s.at(newFn.Pos()), "New must publish the canonical %s constructor signature in %s.go", peer.entry, peer.name)
	}
}

func (s *stage3Typed) checkEntryVerb(issues *stage3Issues, p *stage3Package, peer stage3Peer, verb stage3Verb, methods *types.MethodSet, fns map[*types.Func]*ast.FuncDecl) {
	dir := "subsystems/" + peer.name
	method := methods.Lookup(p.pkg, verb.name)
	if method == nil {
		issues.add(dir, "missing %s.%s", peer.entry, verb.name)
		return
	}
	methodDecl := fns[method.Obj().(*types.Func)]
	if methodDecl == nil || path.Base(s.fset.PositionFor(method.Obj().Pos(), false).Filename) != peer.name+".go" {
		issues.add(dir, "%s.%s must be declared in %s.go", peer.entry, verb.name, peer.name)
	} else if body := methodDecl.Body; body == nil || stage3DelegateLines(s.stage3Source, body) > 3 ||
		!stage3ThinDelegate(methodDecl, p.info, verb, peer.named) {
		issues.add(s.at(methodDecl.Pos()), "%s.%s must be a thin delegate (at most three non-comment lines)", peer.entry, verb.name)
	}
	mirror, ok := p.pkg.Scope().Lookup(verb.name).(*types.Func)
	if !ok {
		issues.add(dir, "missing %s shorthand", verb.name)
		return
	}
	if !types.Identical(mirror.Type(), method.Obj().Type()) {
		issues.add(s.at(mirror.Pos()), "%s shorthand signature differs from entry method", verb.name)
	}
	node := fns[mirror]
	mirrorFile := path.Base(s.fset.PositionFor(mirror.Pos(), false).Filename)
	if node == nil || node.Body == nil || peer.named != (mirrorFile == "named.go") ||
		stage3DelegateLines(s.stage3Source, node.Body) != 1 || !stage3Mirror(node, p.info, verb, peer.named) {
		if peer.named {
			issues.add(s.at(mirror.Pos()), "%s must be a one-line default-entry shorthand in named.go", verb.name)
		} else {
			issues.add(s.at(mirror.Pos()), "%s must be a one-line initialized Tier 2 mirror in an entry or domain file", verb.name)
		}
	}
}

func stage3OnlyCall(body *ast.BlockStmt) *ast.CallExpr {
	if body == nil || len(body.List) != 1 {
		return nil
	}
	switch stmt := body.List[0].(type) {
	case *ast.ReturnStmt:
		if len(stmt.Results) == 1 {
			call, _ := ast.Unparen(stmt.Results[0]).(*ast.CallExpr)
			return call
		}
	case *ast.ExprStmt:
		call, _ := ast.Unparen(stmt.X).(*ast.CallExpr)
		return call
	}
	return nil
}

func stage3CallObject(info *types.Info, expr ast.Expr) types.Object {
	switch expr := ast.Unparen(expr).(type) {
	case *ast.Ident:
		return info.Uses[expr]
	case *ast.SelectorExpr:
		return info.Uses[expr.Sel]
	}
	return nil
}

func stage3ThinDelegate(fn *ast.FuncDecl, info *types.Info, verb stage3Verb, named bool) bool {
	if !named && stage3Mirror(fn, info, verb, false) {
		return true
	}
	call := stage3OnlyCall(fn.Body)
	if call == nil || !stage3Forwarded(fn, info, call.Args) {
		return false
	}
	target, _ := stage3CallObject(info, call.Fun).(*types.Func)
	if target == nil || target.Pkg() != info.Defs[fn.Name].Pkg() {
		return false
	}
	sig := target.Type().(*types.Signature)
	if !named {
		return target.Name() == verb.name && sig.Recv() == nil
	}
	sel, ok := ast.Unparen(call.Fun).(*ast.SelectorExpr)
	if !ok || sig.Recv() == nil || target.Name() != verb.name {
		return false
	}
	owner := stage3Named(sig.Recv().Type())
	field, ok := ast.Unparen(sel.X).(*ast.SelectorExpr)
	if !ok || owner == nil || owner.Obj().Name() != "engine" || len(fn.Recv.List[0].Names) != 1 {
		return false
	}
	receiver, ok := ast.Unparen(field.X).(*ast.Ident)
	return ok && info.Uses[receiver] == info.Defs[fn.Recv.List[0].Names[0]]
}

func stage3Mirror(fn *ast.FuncDecl, info *types.Info, verb stage3Verb, named bool) bool {
	call := stage3OnlyCall(fn.Body)
	if call == nil {
		return false
	}
	outer, ok := ast.Unparen(call.Fun).(*ast.SelectorExpr)
	if !ok {
		return false
	}
	inner, ok := ast.Unparen(outer.X).(*ast.CallExpr)
	if !ok {
		return false
	}
	constructor, _ := stage3CallObject(info, inner.Fun).(*types.Func)
	method, _ := stage3CallObject(info, outer).(*types.Func)
	if constructor == nil || method == nil || constructor.Pkg() != info.Defs[fn.Name].Pkg() ||
		method.Pkg() != constructor.Pkg() || constructor.Type().(*types.Signature).Recv() != nil {
		return false
	}
	if named {
		return constructor.Name() == "defaultEntry" && method.Name() == verb.name &&
			len(inner.Args) == 0 && stage3Forwarded(fn, info, call.Args)
	}
	return constructor.Name() == verb.constructor && method.Name() == verb.method &&
		len(inner.Args) == 1 && stage3Forwarded(fn, info, append(slices.Clone(inner.Args), call.Args...))
}

func stage3Forwarded(fn *ast.FuncDecl, info *types.Info, args []ast.Expr) bool {
	var params []*ast.Ident
	for _, field := range fn.Type.Params.List {
		params = append(params, field.Names...)
	}
	if len(args) != len(params) {
		return false
	}
	for i, expr := range args {
		id, ok := ast.Unparen(expr).(*ast.Ident)
		if !ok || info.Uses[id] != info.Defs[params[i]] {
			return false
		}
	}
	return true
}

func (s *stage3Typed) checkNamedCatalog(issues *stage3Issues, p *stage3Package, peer stage3Peer, entry *types.TypeName, fns map[*types.Func]*ast.FuncDecl) {
	namedType := s.importPath("subsystems/values")
	if !peer.named {
		for id, obj := range p.info.Uses {
			if _, ok := obj.(*types.TypeName); ok && obj.Pkg() != nil &&
				obj.Pkg().Path() == namedType && obj.Name() == "Named" {
				issues.add(s.at(id.Pos()), "stateless %s cannot use a named instance catalog", peer.name)
			}
		}
	}
	registry := map[types.Object]bool{}
	for _, name := range p.pkg.Scope().Names() {
		obj, ok := p.pkg.Scope().Lookup(name).(*types.Var)
		if !ok {
			continue
		}
		n := stage3Named(obj.Type())
		if n == nil || n.Obj().Name() != "Named" || n.Obj().Pkg() == nil || n.Obj().Pkg().Path() != namedType {
			continue
		}
		if !peer.named {
			issues.add(s.at(obj.Pos()), "stateless %s cannot have a named catalog", peer.name)
		} else if n.TypeArgs().Len() == 1 && types.Identical(n.TypeArgs().At(0), types.NewPointer(entry.Type())) {
			registry[obj] = true
		}
	}
	if peer.named && len(registry) != 1 {
		issues.add(s.at(entry.Pos()), "%s must own one values.Named[*%s] catalog", peer.name, peer.entry)
	}
	for _, name := range []string{"Register", "Get", "Remove", "Keys"} {
		obj := p.pkg.Scope().Lookup(name)
		if !peer.named {
			if obj != nil {
				issues.add(s.at(obj.Pos()), "stateless %s cannot have a %s catalog verb", peer.name, name)
			}
			continue
		}
		fn, _ := obj.(*types.Func)
		node := fns[fn]
		if node == nil || !s.catalogDelegate(node, p.info, registry) {
			issues.add(s.at(entry.Pos()), "%s.%s must delegate to its typed named catalog from named.go", peer.name, name)
		}
	}
	if !peer.named {
		return
	}
	defaultFn, _ := p.pkg.Scope().Lookup("defaultEntry").(*types.Func)
	node := fns[defaultFn]
	if node == nil || node.Body == nil || len(node.Body.List) == 0 || !stage3DefaultLookup(node, p, registry) {
		issues.add(s.at(entry.Pos()), "%s.defaultEntry must resolve the literal default name from the catalog", peer.name)
	}
}

func (s *stage3Typed) catalogDelegate(fn *ast.FuncDecl, info *types.Info, registry map[types.Object]bool) bool {
	call := stage3OnlyCall(fn.Body)
	if call == nil || path.Base(s.fset.PositionFor(fn.Pos(), false).Filename) != "named.go" {
		return false
	}
	sel, ok := ast.Unparen(call.Fun).(*ast.SelectorExpr)
	return ok && sel.Sel.Name == fn.Name.Name && registry[stage3CallObject(info, sel.X)] &&
		stage3Forwarded(fn, info, call.Args)
}

func stage3DefaultLookup(fn *ast.FuncDecl, p *stage3Package, registry map[types.Object]bool) bool {
	entries := map[types.Object]bool{}
	for _, stmt := range fn.Body.List {
		assign, ok := stmt.(*ast.AssignStmt)
		if ok && len(assign.Lhs) == 2 && len(assign.Rhs) == 1 {
			if id, ok := assign.Lhs[0].(*ast.Ident); ok && id.Name != "_" &&
				stage3IsDefaultGet(assign.Rhs[0], p, registry) {
				entries[p.info.ObjectOf(id)] = true
			}
		}
	}
	last, ok := fn.Body.List[len(fn.Body.List)-1].(*ast.ReturnStmt)
	if !ok || len(last.Results) != 1 {
		return false
	}
	id, ok := ast.Unparen(last.Results[0]).(*ast.Ident)
	return ok && entries[p.info.Uses[id]]
}

func stage3IsDefaultGet(expr ast.Expr, p *stage3Package, registry map[types.Object]bool) bool {
	call, ok := ast.Unparen(expr).(*ast.CallExpr)
	if !ok || len(call.Args) != 1 || !stage3LiteralString(call.Args[0], "default") {
		return false
	}
	switch expr := ast.Unparen(call.Fun).(type) {
	case *ast.Ident:
		return expr.Name == "Get" && p.info.Uses[expr] == p.pkg.Scope().Lookup("Get")
	case *ast.SelectorExpr:
		return expr.Sel.Name == "Get" && registry[stage3CallObject(p.info, expr.X)]
	}
	return false
}

func (s *stage3Typed) effectSelectors(onlyDir string) stage3Issues {
	var issues stage3Issues
	s.eachPackage(func(dir string, p *stage3Package) {
		if onlyDir != "" && dir != onlyDir {
			return
		}
		issues = append(issues, p.issues...)
		adapter, isAdapter := stage3AdapterNamed(strings.TrimPrefix(dir, "ext/"))
		isAdapter = isAdapter && strings.HasPrefix(dir, "ext/")
		for _, file := range p.files {
			ast.Inspect(file.ast, func(n ast.Node) bool {
				id, ok := n.(*ast.Ident)
				if !ok {
					return true
				}
				obj := p.info.Uses[id]
				if obj == nil || obj.Pkg() == nil {
					return true
				}
				target := obj.Pkg().Path()
				if stage3EffectPackage(target) || stage3FileEffect(obj) {
					if isAdapter && slices.Contains(adapter.effects, target) {
						return true
					}
					if stage3RecordEmbed(file, target) && obj.Name() == "FS" {
						return true
					}
					if stage3BootstrapImport(file, target) && stage3BootstrapSelector(file, target, obj.Name()) {
						return true
					}
					issues.add(s.at(id.Pos()), "effect selector %s.%s bypasses its declared adapter", target, obj.Name())
				}
				if dir == "subsystems/values" && stage3EffectSelector(obj) {
					issues.add(s.at(id.Pos()), "values has ambient effect %s.%s", target, obj.Name())
				}
				return true
			})
		}
	})
	return issues
}

func (s *stage3Typed) cleanRoom() stage3Issues {
	var issues stage3Issues
	s.eachPackage(func(dir string, p *stage3Package) {
		issues = append(issues, p.issues...)
		peer, inPeer := stage3PeerNamed(strings.TrimPrefix(dir, "subsystems/"))
		for _, file := range p.files {
			for _, decl := range file.ast.Decls {
				ast.Inspect(decl, func(node ast.Node) bool {
					switch n := node.(type) {
					case *ast.TypeSpec:
						obj, ok := p.info.Defs[n.Name].(*types.TypeName)
						if ok {
							structure := stage3Struct(obj.Type())
							if stage3ModalType(obj.Type()) || stage3EmbeddedModal(structure) {
								issues.add(s.at(n.Pos()), "local modal type %s bypasses the shared ViewNode overlay", n.Name)
							}
						}
					case *ast.CompositeLit:
						s.checkCompiledInstance(&issues, p.info, n)
					case *ast.Ident:
						if field, ok := p.info.Defs[n].(*types.Var); ok && field.IsField() && propertyExclusion(n.Name) {
							issues.add(s.at(n.Pos()), "property hiding/exclusion %s", n.Name)
						}
						obj := p.info.Uses[n]
						if name, ok := obj.(*types.TypeName); ok && stage3ModalType(name.Type()) {
							issues.add(s.at(n.Pos()), "custom modal type bypasses the shared ViewNode overlay")
						}

						if inPeer && obj != nil && obj.Pkg() != nil {
							target, isPeer := strings.CutPrefix(obj.Pkg().Path(), s.module+"/subsystems/")
							other, declared := stage3PeerNamed(target)
							if isPeer && declared && other.name != peer.name && !stage3PeerExport(obj, other) {
								issues.add(s.at(n.Pos()), "peer %s uses %s.%s outside its entry API", peer.name, other.name, obj.Name())
							}
						}
					}
					return true
				})
			}
		}
	})
	return issues
}

func stage3PeerExport(obj types.Object, peer stage3Peer) bool {
	switch v := obj.(type) {
	case *types.PkgName:
		return true
	case *types.Var:
		return v.IsField() // Field selectors are checked against their declaring type.
	case *types.Const:
		return false
	case *types.Func:
		if recv := v.Type().(*types.Signature).Recv(); recv != nil {
			// Results are opaque and their methods are the value boundary.
			return v.Exported()
		}
		return v.Name() == "New" || slices.ContainsFunc(peer.verbs, func(verb stage3Verb) bool { return verb.name == v.Name() })
	case *types.TypeName:
		// Only the entry, its constructor inputs and declared flat inputs
		// are named by another peer; returned values can be consumed directly.
		return v.Name() == peer.entry || slices.Contains(stage3Descriptors["subsystems/"+peer.name], v.Name()) ||
			stage3PublishedResult(v, peer)
	}
	return false
}

func stage3PublishedResult(candidate *types.TypeName, peer stage3Peer) bool {
	entry, ok := candidate.Pkg().Scope().Lookup(peer.entry).(*types.TypeName)
	if !ok {
		return false
	}
	methods := types.NewMethodSet(types.NewPointer(entry.Type()))
	found := false
	for _, verb := range peer.verbs {
		method := methods.Lookup(candidate.Pkg(), verb.name)
		if method == nil {
			continue
		}
		for result := range method.Type().(*types.Signature).Results().Variables() {
			stage3WalkContainers(result.Type(), func(t types.Type) {
				if named := stage3Named(t); named != nil && named.Obj() == candidate {
					found = true
				}
			})
		}
	}
	return found
}

func stage3ModalType(typ types.Type) bool {
	n := stage3Named(typ)
	return n != nil && n.Obj().Pkg() != nil &&
		n.Obj().Pkg().Path() == "ofam.dev/ochazuke/modal" && n.Obj().Name() == "Modal"
}

func stage3EmbeddedModal(strct *types.Struct) bool {
	if strct == nil {
		return false
	}
	for field := range strct.Fields() {
		if stage3ModalType(field.Type()) {
			return true
		}
	}
	return false
}

func (s *stage3Typed) checkCompiledInstance(issues *stage3Issues, info *types.Info, n *ast.CompositeLit) {
	typ := info.TypeOf(n)
	if typ == nil || len(n.Elts) == 0 {
		return
	}
	named := stage3Named(typ)
	if stage3ModalType(typ) {
		issues.add(s.at(n.Pos()), "custom modal literal bypasses the shared ViewNode overlay")
	}
	if named != nil && named.Obj().Pkg() != nil &&
		strings.HasPrefix(named.Obj().Pkg().Path(), "ofam.dev/ochazuke/") {
		switch named.Obj().Name() {
		case "Binding", "BindingDef", "Mode", "ModeSpec", "NounDef", "PageDef", "SettingDef", "Theme", "ThemeDef":
			for _, elt := range n.Elts {
				if kv, ok := elt.(*ast.KeyValueExpr); ok {
					id, _ := ast.Unparen(kv.Key).(*ast.Ident)
					if id != nil && slices.Contains([]string{"Name", "ID", "Key", "Keys", "Command", "Base"}, id.Name) &&
						stage3ConstantValue(info, kv.Value) {
						issues.add(s.at(n.Pos()), "compiled UI instance %s must be supplied by JSON data", named.Obj().Name())
						break
					}
				}
			}
		}
	}
	for _, elt := range n.Elts {
		kv, ok := elt.(*ast.KeyValueExpr)
		if !ok {
			continue
		}
		if strings.Contains(types.TypeString(typ, stage3Qualifier), "ofam.dev/ochazuke/") &&
			(stage3LiteralString(kv.Key, "normal") || stage3LiteralString(kv.Key, "edit")) {
			issues.add(s.at(kv.Pos()), "compiled mode table key %s", kv.Key)
		}
	}
}

func stage3ConstantValue(info *types.Info, value ast.Expr) bool {
	if info.Types[value].Value != nil {
		return true
	}
	list, ok := ast.Unparen(value).(*ast.CompositeLit)
	return ok && len(list.Elts) != 0 && slices.ContainsFunc(list.Elts, func(item ast.Expr) bool {
		return stage3ConstantValue(info, item)
	})
}
