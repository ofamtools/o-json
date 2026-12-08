package transforms

import (
	"fmt"

	"ofam.dev/o-json/subsystems/values"
)

type Pipeline struct {
	input  values.TransformInput
	recipe Recipe
}

func NewPipeline(input values.TransformInput) Pipeline {
	return Pipeline{input: input, recipe: NewRecipe(input.Recipe)}
}

func (p Pipeline) Evaluate() (values.Change, error) {
	out, _, remap, err := p.run(!p.input.Revision.Equal(values.Revision{}))
	if err != nil {
		return values.Change{}, err
	}
	return values.NewChange(values.ChangeInput{Base: p.input.Revision, Value: out, Remap: remap}), nil
}

// Replay resolves recorded steps against the same ordered pipeline used
// for previews before evaluating the complete recipe.
func (p Pipeline) Replay() (values.Change, error) {
	input := p.input
	steps := p.recipe.Steps()
	input.Recipe.Steps = make([]Step, 0, len(steps))
	for i, op := range steps {
		if op.Kind != "scope" {
			resolved, err := NewPipeline(input).Resolve(op)
			if err != nil {
				return values.Change{}, fmt.Errorf("recipe %w", stepError(i, op, err))
			}
			op = resolved
		}
		input.Recipe.Steps = append(input.Recipe.Steps, op)
	}
	return NewPipeline(input).Evaluate()
}

func (p Pipeline) apply() (Value, Path, error) {
	value, scope, _, err := p.run(false)
	return value, scope, err
}

func (p Pipeline) run(track bool) (Value, Path, values.PathMap, error) {
	if err := p.recipe.validateVersion(); err != nil {
		return Value{}, Path{}, values.PathMap{}, err
	}
	if p.input.JSON.Encode == nil || p.input.JSON.Decode == nil {
		return Value{}, Path{}, values.PathMap{}, fmt.Errorf("transform evaluation requires the ordered JSON codec")
	}
	e := evaluator{json: p.input.JSON}
	root, scope := p.input.Root, Path{}
	tracker := trackPaths(root, track)
	for i, step := range p.recipe.Steps() {
		op, err := Normalize(step)
		if err != nil {
			return Value{}, Path{}, values.PathMap{}, stepError(i, step, err)
		}
		next, nextScope, err := e.step(root, scope, op)
		if err != nil {
			return Value{}, Path{}, values.PathMap{}, stepError(i, step, err)
		}
		tracker.Advance(e, root, next, scope, op)
		root, scope = next, nextScope
	}
	return root, scope, tracker.Map(), nil
}

type evaluator struct {
	json values.JSONCodec
}

func (e evaluator) stringify(value Value) string {
	if value.Kind() == values.StringKind {
		s, _ := value.Scalar()
		return s.String()
	}
	raw, _ := e.json.Encode(value)
	return string(raw)
}

func (e evaluator) step(root Value, scope Path, op Step) (Value, Path, error) {
	if op.Kind == "scope" {
		if op.Mode == "select" {
			return Select(root, op.Path), Path{}, nil
		}
		return root, op.Path, nil
	}
	value, err := updatePath(root, scope, func(v Value) (Value, error) { return e.operation(v, op) })
	return value, scope, err
}

func (e evaluator) operation(v Value, op Step) (Value, error) {
	switch op.Kind {
	case "project":
		return Projection(op.Paths).Apply(v), nil
	case "flatten":
		relation, err := flatten(v, values.Revision{}, op)
		return RelationValue(relation), err
	case "array-object", "object-array", "object-values", "object-keys", "wrap-object", "wrap-array", "hoist", "nest":
		return e.reshape(v, op)
	case "group":
		return e.group(v, op)
	case "rename", "drop":
		return renameOrDrop(v, op)
	case "sort":
		items, err := needArray(v, "sort")
		if err != nil {
			return Value{}, err
		}
		return arrayValue(sortedRows(items, op.Field, op.Desc)), nil
	case "filter":
		return e.filterRows(v, op)
	default:
		return e.restructure(v, op)
	}
}

func (e evaluator) reshape(v Value, op Step) (Value, error) {
	switch op.Kind {
	case "array-object":
		return e.arrayToObject(v, mustPath(op.Field))
	case "object-array":
		return objectToArray(v, op.Name)
	case "object-values":
		return objectValues(v)
	case "object-keys":
		return objectKeys(v)
	case "wrap-object":
		return Object{{Key: op.Name, Value: v}}.value(), nil
	case "wrap-array":
		return arrayValue([]Value{v}), nil
	case "hoist":
		return hoistFields(v, op.Field, op.Fields)
	default:
		return nestFields(v, op.Name, op.Fields)
	}
}

func (e evaluator) restructure(v Value, op Step) (Value, error) {
	switch op.Kind {
	case "coalesce":
		return coalesce(v, op.Fields, op.Name)
	case "cast":
		return e.cast(v, op)
	case "dedupe":
		return e.dedupe(v, op.Field)
	case "unwind":
		return unwind(v, op.Field, op.PreserveEmpty)
	case "redact":
		return redact(v, op.Fields, op.Query, op.Name), nil
	case "pivot":
		return e.pivot(v, op.Fields, op.Field, op.Name)
	case "unpivot":
		return unpivot(v, op.Fields, op.Field, op.Name)
	default:
		return Value{}, fmt.Errorf("unknown operation %q", op.Kind)
	}
}
