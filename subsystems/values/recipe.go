package values

import (
	"encoding/json"
	"fmt"
	"regexp"
	"slices"
	"strings"
)

// Selection represents one node of a planned path projection tree.
type Selection struct {
	part     Segment
	terminal bool
	column   string
	children []*Selection
}

func BuildProjection(paths []Path) *Selection { return BuildSelection(paths, nil) }

func BuildSelection(paths []Path, columns []string) *Selection {
	root := &Selection{}
	for i, path := range paths {
		node := root
		for depth := range path.Depth() {
			part, _ := path.At(depth)
			node = node.child(part)
		}
		if columns == nil {
			node.mark("")
		} else if columns[i] != "" {
			node.mark(columns[i])
		}
	}
	return root
}

func (s *Selection) child(part Segment) *Selection {
	for _, candidate := range s.children {
		if candidate.Segment().Matches(part) && part.Matches(candidate.Segment()) {
			return candidate
		}
	}
	child := &Selection{part: part}
	s.children = append(s.children, child)
	return child
}

func (s *Selection) mark(column string)     { s.terminal, s.column = true, column }
func (s *Selection) Segment() Segment       { return s.part }
func (s *Selection) Terminal() bool         { return s.terminal }
func (s *Selection) Column() string         { return s.column }
func (s *Selection) ChildCount() int        { return len(s.children) }
func (s *Selection) Child(i int) *Selection { return s.children[i] }

func (s *Selection) HasArray() bool {
	if s.part.IsWildcard() {
		return true
	}
	for _, child := range s.children {
		if child.HasArray() {
			return true
		}
	}
	return false
}

// Terms visits terminal selections in column order.
func (s *Selection) Terms(relative Path, visit func(*Selection, Path)) {
	if s.terminal {
		visit(s, relative)
	}
	for _, child := range s.children {
		child.Terms(relative.Child(child.Segment()), visit)
	}
}

func (s *Selection) NullRow() Value {
	var fields []Field
	s.Terms(Path{}, func(term *Selection, _ Path) {
		fields = append(fields, Field{Key: term.Column()})
	})
	return NewValue(ValueInput{Kind: ObjectKind, Fields: fields})
}

// GrainError exposes the concrete choice between tied schema branches.
type GrainError struct {
	candidates []Path
}

func NewGrainError(candidates []Path) *GrainError {
	return &GrainError{candidates: slices.Clone(candidates)}
}

func (e *GrainError) Candidates() []Path { return slices.Clone(e.candidates) }

func (e *GrainError) Error() string {
	names := make([]string, len(e.candidates))
	for i, path := range e.candidates {
		names[i] = path.String()
	}
	return "fields span unrelated arrays (" + strings.Join(names, ", ") + "): choose a row grain or a cross join"
}

func arrayPrefix(p Path) Path {
	for i := p.Depth() - 1; i >= 0; i-- {
		part, _ := p.At(i)
		if part.IsWildcard() {
			return p.Prefix(i + 1)
		}
	}
	return Path{}
}

func arrayDepth(p Path) int {
	count := 0
	for i := range p.Depth() {
		part, _ := p.At(i)
		if part.IsWildcard() {
			count++
		}
	}
	return count
}

func branchArrays(paths []Path) []Path {
	var prefixes []Path
	for _, path := range paths {
		if prefix := arrayPrefix(path); !prefix.IsRoot() {
			prefixes = append(prefixes, prefix)
		}
	}
	var out []Path
	seen := map[string]bool{}
	for _, parent := range prefixes {
		deepest := !seen[parent.String()]
		for _, child := range prefixes {
			if child.Depth() > parent.Depth() && child.Prefix(parent.Depth()).Equal(parent) {
				deepest = false
			}
		}
		if deepest {
			seen[parent.String()] = true
			out = append(out, parent)
		}
	}
	return out
}

func autoGrain(paths []Path) (grain Path, ties []Path) {
	depth := -1
	for _, candidate := range branchArrays(paths) {
		switch d := arrayDepth(candidate); {
		case d > depth:
			depth, ties = d, []Path{candidate}
		case d == depth:
			ties = append(ties, candidate)
		}
	}
	if len(ties) == 1 {
		return ties[0], nil
	}
	return Path{}, ties
}

func grainFields(paths []Path, grain Path) []Path {
	var selected []Path
	for _, path := range paths {
		prefix := arrayPrefix(path)
		if prefix.Depth() <= grain.Depth() && grain.Prefix(prefix.Depth()).Equal(prefix) {
			selected = append(selected, path)
		}
	}
	return selected
}

// FlattenSelection plans the column selection tree for a flatten step.
func FlattenSelection(op Step) (*Selection, error) {
	paths := op.Paths
	if !op.Cross {
		grain := op.Grain
		if grain.IsRoot() {
			var ties []Path
			if grain, ties = autoGrain(paths); ties != nil {
				return nil, NewGrainError(ties)
			}
		}
		paths = grainFields(paths, grain)
	}
	columns := ColumnNames(paths)
	if !op.Grain.IsRoot() {
		paths = append(slices.Clone(paths), op.Grain)
		columns = append(columns, "")
	}
	return BuildSelection(paths, columns), nil
}

func ColumnNames(paths []Path) []string {
	tokens := make([][]string, len(paths))
	depth := make([]int, len(paths))
	for i, path := range paths {
		tokens[i] = columnTokens(path)
		depth[i] = 1
	}
	names := expandColumnNames(tokens, depth)
	count := map[string]int{}
	for _, name := range names {
		count[name]++
	}
	used := map[string]bool{}
	for i, path := range paths {
		if count[names[i]] > 1 {
			names[i] = path.String()
		}
		base := names[i]
		for n := 2; used[names[i]]; n++ {
			names[i] = fmt.Sprintf("%s#%d", base, n)
		}
		used[names[i]] = true
	}
	return names
}

func columnTokens(path Path) []string {
	var tokens []string
	for i := range path.Depth() {
		part, _ := path.At(i)
		if index, ok := part.Index(); ok {
			label := fmt.Sprintf("[%d]", index)
			if len(tokens) == 0 {
				tokens = append(tokens, label)
			} else {
				tokens[len(tokens)-1] += label
			}
		} else if key, ok := part.Key(); ok {
			tokens = append(tokens, key)
		}
	}
	if len(tokens) == 0 {
		return []string{"value"}
	}
	return tokens
}

func expandColumnNames(tokens [][]string, depth []int) []string {
	names := make([]string, len(tokens))
	for {
		count := map[string]int{}
		for i, segments := range tokens {
			names[i] = strings.Join(segments[max(len(segments)-depth[i], 0):], ".")
			count[names[i]]++
		}
		expanded := false
		for i, segments := range tokens {
			if count[names[i]] > 1 && depth[i] < len(segments) {
				depth[i]++
				expanded = true
			}
		}
		if !expanded {
			return names
		}
	}
}

// ASCIILower matches jq's ascii_downcase.
func ASCIILower(s string) string {
	b := []byte(s)
	for i, c := range b {
		if c >= 'A' && c <= 'Z' {
			b[i] = c + 32
		}
	}
	return string(b)
}

// JSONNumber reports whether s is a JSON number literal.
func JSONNumber(s string) (float64, bool) {
	s = strings.TrimSpace(s)
	var n json.Number
	if json.Unmarshal([]byte(s), &n) != nil || s == "" {
		return 0, false
	}
	f, err := n.Float64()
	return f, err == nil
}

// Recipe owns a defensive snapshot of an ordered pipeline definition.
type Recipe struct {
	steps   []Step
	version string
}

func NewRecipe(input RecipeInput) Recipe {
	return Recipe{steps: cloneRecipeSteps(input.Steps), version: input.Version}
}

func (r Recipe) Validate() error {
	if r.version != "" && r.version != "1" {
		return fmt.Errorf("unsupported recipe version %q", r.version)
	}
	for i, step := range r.steps {
		if _, err := NormalizeStep(step); err != nil {
			return fmt.Errorf("step %d (%s): %w", i+1, step.Kind, err)
		}
	}
	return nil
}

func (r Recipe) Steps() []Step { return cloneRecipeSteps(r.steps) }

func cloneRecipeSteps(steps []Step) []Step {
	out := slices.Clone(steps)
	for i := range out {
		out[i].Paths = slices.Clone(out[i].Paths)
		out[i].Fields = slices.Clone(out[i].Fields)
	}
	return out
}

// NormalizeStep validates a declarative step and fills its defaults.
func NormalizeStep(op Step) (Step, error) {
	switch op.Kind {
	case "project", "flatten", "scope":
		return normalizeSelectionStep(op)
	case "array-object", "object-array", "wrap-object", "wrap-array", "object-values", "object-keys", "hoist", "nest":
		return normalizeShapeStep(op)
	case "group", "rename", "drop", "sort", "filter":
		return normalizeRowStep(op)
	default:
		if norm, handled, err := normalizeRestructureStep(op); handled {
			return norm, err
		}
		return op, fmt.Errorf("unknown operation %q", op.Kind)
	}
}

func normalizeSelectionStep(op Step) (Step, error) {
	var err error
	switch op.Kind {
	case "project":
		if len(op.Paths) == 0 {
			err = fmt.Errorf("project needs at least one path")
		}
	case "flatten":
		if len(op.Paths) == 0 {
			err = fmt.Errorf("flatten needs fields (ResolveOperation fills them from the data)")
		} else if !op.Grain.IsRoot() && !lastPathSegment(op.Grain).IsWildcard() {
			err = fmt.Errorf("row grain %s is not an array path", op.Grain)
		}
	case "scope":
		if op.Mode != "" && op.Mode != "select" {
			err = fmt.Errorf("scope mode %q is not select", op.Mode)
		}
	}
	return op, err
}

func normalizeShapeStep(op Step) (Step, error) {
	var err error
	switch op.Kind {
	case "array-object":
		err = validateArrayKeyStep(op)
	case "object-array":
		if op.Name == "" {
			op.Name = "key"
		}
	case "wrap-object":
		if op.Name == "" {
			op.Name = "value"
		}
	case "hoist":
		err = requireStepField(op, op.Field, "a nested object key")
	case "nest":
		if err = requireStepField(op, op.Name, "a target object key"); err == nil && len(op.Fields) == 0 {
			err = fmt.Errorf("nest needs at least one field")
		}
	}
	return op, err
}

func validateArrayKeyStep(op Step) error {
	if err := requireStepField(op, op.Field, "a key field"); err != nil {
		return err
	}
	path, err := ParsePath(op.Field)
	if err == nil && (!path.IsConcrete() || path.IsRoot()) {
		return fmt.Errorf("array-object key field %q must name one value", op.Field)
	}
	return err
}

func requireStepField(op Step, value, what string) error {
	if value == "" {
		return fmt.Errorf("%s needs %s", op.Kind, what)
	}
	return nil
}

func normalizeRowStep(op Step) (Step, error) {
	switch op.Kind {
	case "group":
		return normalizeGroupStep(op)
	case "rename":
		return op, validateRenameStep(op)
	case "drop":
		return op, requireStepField(op, op.Field, "a column")
	case "filter":
		return normalizeFilterStep(op)
	default:
		return op, nil
	}
}

func normalizeGroupStep(op Step) (Step, error) {
	if op.Name == "" {
		op.Name = "rows"
	}
	if op.Mode == "" {
		op.Mode = "array"
	}
	err := requireStepField(op, op.Field, "a column")
	if err == nil && op.Name == op.Field {
		return op, fmt.Errorf("group column %q and nested column name are the same", op.Field)
	}
	if op.Mode != "array" && op.Mode != "object" {
		return op, fmt.Errorf("group mode %q is not array or object", op.Mode)
	}
	return op, err
}

func validateRenameStep(op Step) error {
	if err := requireStepField(op, op.Field, "a column"); err != nil {
		return err
	}
	if err := requireStepField(op, op.Name, "a new name"); err != nil {
		return err
	}
	if op.Name == op.Field {
		return fmt.Errorf("rename %q to itself", op.Field)
	}
	return nil
}

func normalizeFilterStep(op Step) (Step, error) {
	var err error
	if op.Mode == "" {
		op.Mode = "substring"
	}
	switch op.Mode {
	case "regex":
		if _, e := regexp.Compile(op.Query); e != nil {
			err = fmt.Errorf("invalid regex %q: %v", op.Query, strings.TrimPrefix(e.Error(), "error parsing regexp: "))
		}
	case "gt", "lt":
		if _, ok := JSONNumber(op.Query); !ok {
			err = fmt.Errorf("filter %s needs a number, got %q", op.Mode, op.Query)
		}
	case "substring", "fuzzy", "eq", "ne", "contains":
	default:
		err = fmt.Errorf("unknown filter mode %q", op.Mode)
	}
	return op, err
}

func lastPathSegment(p Path) Segment {
	part, _ := p.At(p.Depth() - 1)
	return part
}

func normalizeRestructureStep(op Step) (Step, bool, error) {
	switch op.Kind {
	case "coalesce":
		return op, true, validateCoalesceStep(op)
	case "cast":
		return op, true, validateCastStep(op.Mode)
	case "dedupe":
		if op.Field != "" {
			return op, true, validateFieldPathStep(op.Kind, op.Field)
		}
		return op, true, nil
	case "unwind":
		if op.Field == "" {
			return op, true, fmt.Errorf("unwind needs field (nested array key or path)")
		}
		return op, true, validateFieldPathStep(op.Kind, op.Field)
	case "redact", "pivot", "unpivot":
		return normalizeReshapeStep(op)
	}
	return op, false, nil
}

func validateCoalesceStep(op Step) error {
	if len(op.Fields) == 0 {
		return fmt.Errorf("coalesce needs fields (candidate paths)")
	}
	if op.Name == "" {
		return fmt.Errorf("coalesce needs name (target field)")
	}
	for _, field := range op.Fields {
		if err := validateFieldPathStep(op.Kind, field); err != nil {
			return err
		}
	}
	return nil
}

func validateFieldPathStep(kind, field string) error {
	if _, err := ParsePath(field); err != nil {
		return fmt.Errorf("%s field %q: %w", kind, field, err)
	}
	return nil
}

func validateCastStep(mode string) error {
	switch mode {
	case "":
		return fmt.Errorf("cast needs mode (string, number, int, bool, json)")
	case "string", "number", "int", "bool", "json":
		return nil
	default:
		return fmt.Errorf("cast mode %q is not string, number, int, bool or json", mode)
	}
}

func normalizeReshapeStep(op Step) (Step, bool, error) {
	switch op.Kind {
	case "redact":
		if op.Name == "" {
			op.Name = "[REDACTED]"
		}
		if op.Query != "" {
			if _, err := regexp.Compile(op.Query); err != nil {
				return op, true, fmt.Errorf("redact invalid regex %q: %v", op.Query, err)
			}
		}
		return op, true, nil
	case "pivot":
		if op.Field == "" {
			return op, true, fmt.Errorf("pivot needs field (column whose values become headers)")
		}
		if op.Name == "" {
			return op, true, fmt.Errorf("pivot needs name (value column)")
		}
		return op, true, nil
	case "unpivot":
		if op.Field == "" {
			op.Field = "key"
		}
		if op.Name == "" {
			op.Name = "value"
		}
		if op.Field == op.Name {
			return op, true, fmt.Errorf("unpivot key column %q and value column cannot be the same", op.Field)
		}
		return op, true, nil
	}
	return op, false, nil
}
