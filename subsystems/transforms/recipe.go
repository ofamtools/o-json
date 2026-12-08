package transforms

import (
	"fmt"
	"slices"

	"ofam.dev/o-json/subsystems/values"
)

// Recipe owns a defensive snapshot of the ordered pipeline definition.
type Recipe struct {
	steps   []Step
	version string
}

func NewRecipe(input values.RecipeInput) Recipe {
	return Recipe{steps: cloneSteps(input.Steps), version: input.Version}
}

func (r Recipe) Validate() error {
	if err := r.validateVersion(); err != nil {
		return err
	}
	for i, step := range r.steps {
		if _, err := Normalize(step); err != nil {
			return stepError(i, step, err)
		}
	}
	return nil
}

func (r Recipe) validateVersion() error {
	if r.version != "" && r.version != "1" {
		return fmt.Errorf("unsupported recipe version %q", r.version)
	}
	return nil
}

func (r Recipe) Steps() []Step { return cloneSteps(r.steps) }

func cloneSteps(steps []Step) []Step {
	out := slices.Clone(steps)
	for i := range out {
		out[i].Paths = slices.Clone(out[i].Paths)
		out[i].Fields = slices.Clone(out[i].Fields)
	}
	return out
}

func stepError(index int, step Step, err error) error {
	return fmt.Errorf("step %d (%s): %w", index+1, step.Kind, err)
}
