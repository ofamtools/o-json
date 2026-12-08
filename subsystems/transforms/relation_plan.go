package transforms

import (
	"fmt"
	"slices"
	"strings"

	"ofam.dev/o-json/subsystems/values"
)

type RelationPlan struct {
	input values.RelationInput
}

func NewRelationPlan(input values.RelationInput) RelationPlan {
	input.Fields = slices.Clone(input.Fields)
	return RelationPlan{input: input}
}

func (p RelationPlan) Project() (values.Relation, error) {
	if p.input.Shallow {
		return shallowRelation(p.input.Root, p.input.Revision), nil
	}
	step, err := Resolve(p.input.Root, Step{Kind: "flatten", Paths: p.input.Fields, Grain: p.input.Grain, Cross: p.input.Cross, Inner: p.input.Inner})
	if err != nil {
		return values.Relation{}, err
	}
	return flatten(p.input.Root, p.input.Revision, step)
}

// GrainError exposes the concrete choice between tied schema branches.
type GrainError struct {
	candidates []Path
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

// FlattenSelection shares the same column selection with jq synthesis.
func FlattenSelection(op Step) (*Selection, error) {
	paths := op.Paths
	if !op.Cross {
		grain := op.Grain
		if grain.IsRoot() {
			var ties []Path
			if grain, ties = autoGrain(paths); ties != nil {
				return nil, &GrainError{candidates: ties}
			}
		}
		paths = grainFields(paths, grain)
	}
	columns := ColumnNames(paths)
	if !op.Grain.IsRoot() {
		paths = append(slices.Clone(paths), op.Grain)
		columns = append(columns, "")
	}
	return buildSelection(paths, columns), nil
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
