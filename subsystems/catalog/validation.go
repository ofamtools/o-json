package catalog

import (
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"slices"
	"strings"
	"time"

	"ofam.dev/o-json/subsystems/values"
	"ofam.dev/ochazuke/config"
	"ofam.dev/ochazuke/core"
)

type verbDescriptor struct {
	spec  core.CommandSpec
	atom  string
	steps []verbStep
}

type verbStep struct {
	command string
	args    map[string]any
}

func (v verbDescriptor) Spec() core.CommandSpec { return v.spec }
func (v verbDescriptor) Atom() string           { return v.atom }
func (v verbDescriptor) Steps() []verbStep      { return v.steps }
func (s verbStep) Command() string              { return s.command }
func (s verbStep) Args() map[string]any         { return s.args }

func (s *verbStep) UnmarshalJSON(data []byte) error {
	var fields properties
	if err := json.Unmarshal(data, &fields); err != nil {
		return err
	}
	row := newDefinition(values.Ref{}, fields, "")
	return errors.Join(row.decodeProperty("command", &s.command), row.decodeProperty("args", &s.args))
}

func readVerb(row Definition) (verbDescriptor, error) {
	var spec core.CommandSpec
	var atom string
	var steps []verbStep
	err := errors.Join(row.Decode(&spec), row.decodeProperty("atom", &atom), row.decodeProperty("steps", &steps))
	if err != nil {
		return verbDescriptor{}, row.problem("invalid verb: %v", err)
	}
	if (atom == "") == (len(steps) == 0) {
		return verbDescriptor{}, row.problem("supply either atom or steps")
	}
	return verbDescriptor{spec: spec, atom: atom, steps: steps}, nil
}

func addAtoms(next Definitions, supplied AtomicCatalog) (Definitions, error) {
	atoms := core.DefaultRegistry()
	maps.Copy(atoms, supplied)
	keys := slices.Sorted(maps.Keys(atoms))
	rows := next.All()
	for _, id := range keys {
		spec := atoms[id]
		spec.ID = id
		key := values.Ref{Kind: "atom", ID: id}
		if _, exists := next.ByKey(key); exists {
			return Definitions{}, fmt.Errorf("definition atom:%s already supplied by executable catalog", id)
		}
		var fields properties
		data, err := json.Marshal(spec)
		if err == nil {
			err = json.Unmarshal(data, &fields)
		}
		if err != nil {
			return Definitions{}, fmt.Errorf("atomic command %q: %w", id, err)
		}
		rows = append(rows, newDefinition(key, identify(key.Kind, key.ID, fields), "atomic catalog"))
	}
	return newDefinitions(rows), nil
}

func compileDefinitions(definitions Definitions) error {
	graph := map[values.Ref][]values.Ref{}
	var errs []error
	for _, row := range definitions.All() {
		refs, err := definitions.validate(row)
		graph[row.Key()] = refs
		errs = append(errs, err)
	}
	if err := errors.Join(errs...); err != nil {
		return err
	}
	return validateGraph(definitions, graph)
}

func (d Definitions) validate(row Definition) ([]values.Ref, error) {
	refs, err := d.references(row)
	if err != nil {
		return nil, err
	}
	for _, ref := range refs {
		if _, ok := d.ByKey(ref); !ok {
			return nil, row.problem("unresolved reference %s:%s", ref.Kind, ref.ID)
		}
	}
	return refs, nil
}

func (d Definitions) references(row Definition) ([]values.Ref, error) {
	var refs []values.Ref
	if err := row.decodeProperty("refs", &refs); err != nil {
		return nil, row.problem("invalid refs: %v", err)
	}
	native, err := d.nativeReferences(row)
	return append(refs, native...), err
}

func (d Definitions) nativeReferences(row Definition) ([]values.Ref, error) {
	switch row.Key().Kind {
	case "binding":
		return d.bindingRefs(row)
	case "mode":
		return d.modeRefs(row)
	case "page":
		return d.pageRefs(row)
	case "verb":
		return d.verbRefs(row)
	case "cli":
		return d.cliRefs(row)
	case "theme":
		return nil, validateTheme(row)
	case "setting":
		return nil, validateSetting(row)
	default:
		return nil, nil
	}
}

func (d Definitions) bindingRefs(row Definition) ([]values.Ref, error) {
	var b core.Binding
	if err := row.Decode(&b); err != nil {
		return nil, row.problem("invalid binding: %v", err)
	}
	modes := make([]core.Mode, 0, 1)
	refs := optionalRef("mode", b.Mode)
	if b.Mode != "" {
		modes = append(modes, core.Mode{Name: b.Mode})
	}
	if b.Layer != nil {
		for _, name := range b.Layer.Modes {
			refs = append(refs, values.Ref{Kind: "mode", ID: name})
		}
	}
	var specs []core.CommandSpec
	if b.Command != "" {
		command, ok := d.commandDefinition(b.Command)
		if !ok {
			return nil, row.problem("unknown command %q", b.Command)
		}
		refs = append(refs, command.Key())
		var spec core.CommandSpec
		if err := command.Decode(&spec); err != nil {
			return nil, command.problem("invalid command: %v", err)
		}
		specs = append(specs, spec)
	}
	for _, diag := range config.CheckBindings(modes, []core.Binding{b}, specs...) {
		if diag.Severity == config.SevError {
			return nil, row.problem("%s", diag.Message)
		}
	}
	if len(specs) > 0 {
		return refs, validateArgs(row, b.Args, specs[0])
	}
	return refs, nil
}

func optionalRef(kind, id string) []values.Ref {
	if id == "" {
		return nil
	}
	return []values.Ref{{Kind: kind, ID: id}}
}

func (d Definitions) modeRefs(row Definition) ([]values.Ref, error) {
	var mode core.Mode
	if err := row.Decode(&mode); err != nil {
		return nil, row.problem("invalid mode: %v", err)
	}
	overlay, _ := row.Property("overlay")
	if overlay == true && d.hasNormalBase(mode.Base) {
		return nil, row.problem("overlay mode inherits normal")
	}
	return optionalRef("mode", mode.Base), nil
}

func (d Definitions) hasNormalBase(base string) bool {
	seen := map[string]bool{}
	for base != "" && !seen[base] {
		if base == "normal" {
			return true
		}
		seen[base] = true
		parent, _ := d.ByKey(values.Ref{Kind: "mode", ID: base})
		base = parent.stringProperty("base")
	}
	return false
}

func (d Definitions) pageRefs(row Definition) ([]values.Ref, error) {
	if err := validateView(row); err != nil {
		return nil, err
	}
	mode := row.stringProperty("mode")
	if row.stringProperty("placement") == "overlay" {
		m, _ := d.ByKey(values.Ref{Kind: "mode", ID: mode})
		overlay, _ := m.Property("overlay")
		if overlay != true {
			return nil, row.problem("overlay page requires an isolated mode")
		}
	}
	return optionalRef("mode", mode), nil
}

func validateView(row Definition) error {
	var view json.RawMessage
	if err := row.decodeProperty("view", &view); err != nil {
		return row.problem("invalid page: %v", err)
	}
	if len(view) > 0 {
		if _, err := config.LoadView(view); err != nil {
			return row.problem("invalid page view: %v", err)
		}
	}
	return nil
}

func validateTheme(row Definition) error {
	if raw, ok := row.Property("preset"); ok && raw != nil {
		if _, isMap := raw.(map[string]any); !isMap {
			return row.problem("invalid theme preset: must be an object")
		}
	}
	if raw, ok := row.Property("roles"); ok && raw != nil {
		if _, isMap := raw.(map[string]any); !isMap {
			return row.problem("invalid theme: roles must be an object")
		}
	}
	if raw, ok := row.Property("tones"); ok && raw != nil {
		if _, isMap := raw.(map[string]any); !isMap {
			return row.problem("invalid theme: tones must be an object")
		}
	}
	return nil
}

func (d Definitions) cliRefs(row Definition) ([]values.Ref, error) {
	var action string
	if err := row.decodeProperty("action", &action); err != nil {
		return nil, row.problem("invalid CLI action: %v", err)
	}
	return d.commandRef(row, action)
}

func (d Definitions) commandRef(row Definition, id string) ([]values.Ref, error) {
	command, ok := d.commandDefinition(id)
	if !ok {
		return nil, row.problem("unknown command %q", id)
	}
	return []values.Ref{command.Key()}, nil
}

func (d Definitions) verbRefs(row Definition) ([]values.Ref, error) {
	verb, err := readVerb(row)
	if err != nil {
		return nil, err
	}
	if verb.Atom() != "" {
		return optionalRef("atom", verb.Atom()), nil
	}
	var refs []values.Ref
	for _, step := range verb.Steps() {
		target, ok := d.commandDefinition(step.Command())
		if !ok {
			return nil, row.problem("unknown step command %q", step.Command())
		}
		var spec core.CommandSpec
		if err := target.Decode(&spec); err != nil {
			return nil, target.problem("invalid command: %v", err)
		}
		if err := validateArgs(row, step.Args(), spec); err != nil {
			return nil, err
		}
		refs = append(refs, target.Key())
	}
	return refs, nil
}

func validateGraph(definitions Definitions, graph map[values.Ref][]values.Ref) error {
	seen, active := map[values.Ref]bool{}, map[values.Ref]bool{}
	var walk func(values.Ref) error
	walk = func(key values.Ref) error {
		if active[key] {
			row, _ := definitions.ByKey(key)
			return row.problem("cyclic reference")
		}
		if seen[key] {
			return nil
		}
		seen[key], active[key] = true, true
		for _, next := range graph[key] {
			if err := walk(next); err != nil {
				return err
			}
		}
		delete(active, key)
		return nil
	}
	for _, row := range definitions.All() {
		if err := walk(row.Key()); err != nil {
			return err
		}
	}
	return nil
}

func validateArgs(row Definition, args map[string]any, spec core.CommandSpec) error {
	for _, param := range spec.Params {
		value, exists := args[param.Name]
		if !exists || isArgumentExpression(value) {
			continue
		}
		if !validValue(string(param.Type), value, param.Enum) {
			return row.problem("argument %q for %q expects %s", param.Name, spec.ID, param.Type)
		}
	}
	return nil
}

func isArgumentExpression(value any) bool {
	text, ok := value.(string)
	return ok && strings.HasPrefix(text, "$")
}

func substituteArgs(args, input map[string]any) map[string]any {
	out := maps.Clone(args)
	for key, value := range out {
		text, _ := value.(string)
		if name, exists := strings.CutPrefix(text, "$args."); exists {
			out[key] = input[name]
		}
	}
	return out
}

func validateSetting(row Definition) error {
	var kind string
	var options []string
	err := errors.Join(row.decodeProperty("type", &kind), row.decodeProperty("options", &options))
	if err != nil {
		return row.problem("invalid setting: %v", err)
	}
	value, _ := row.Property("value")
	if !validValue(kind, value, options) {
		return row.problem("setting value does not match type %q", kind)
	}
	return nil
}

func validValue(kind string, value any, options []string) bool {
	if len(options) != 0 {
		text, ok := value.(string)
		return ok && slices.Contains(options, text)
	}
	if validScalarValue(kind, value) {
		return true
	}
	return validStructuredValue(kind, value)
}

func validScalarValue(kind string, value any) bool {
	switch kind {
	case "bool":
		_, ok := value.(bool)
		return ok
	case "string", "path", "enum":
		_, ok := value.(string)
		return ok
	case "int":
		num, ok := value.(float64)
		return ok && num == float64(int64(num))
	case "float", "number":
		_, ok := value.(float64)
		return ok
	case "duration":
		text, _ := value.(string)
		_, err := time.ParseDuration(text)
		return err == nil
	}
	return false
}

func validStructuredValue(kind string, value any) bool {
	switch kind {
	case "list":
		_, ok := value.([]any)
		return ok
	case "object":
		_, ok := value.(map[string]any)
		return ok
	case "ref":
		ref, ok := value.(map[string]any)
		return ok && ref["kind"] != nil && ref["id"] != nil
	case "bool", "string", "path", "enum", "int", "float", "number", "duration":
		return false
	default:
		return true
	}
}

func (d Definition) problem(format string, args ...any) error {
	return fmt.Errorf("%s: %s:%s: %s", d.Source(), d.key.Kind, d.key.ID, fmt.Sprintf(format, args...))
}
