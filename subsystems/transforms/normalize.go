package transforms

import (
	"encoding/json"
	"fmt"
	"regexp"
	"strings"

	"ofam.dev/o-json/subsystems/values"
)

// Normalize validates a declarative step and fills its defaults.
func Normalize(op Step) (Step, error) {
	switch op.Kind {
	case "project", "flatten", "scope":
		return normalizeSelection(op)
	case "array-object", "object-array", "wrap-object", "wrap-array", "object-values", "object-keys", "hoist", "nest":
		return normalizeShape(op)
	case "group", "rename", "drop", "sort", "filter":
		return normalizeRows(op)
	default:
		if norm, handled, err := normalizeRestructure(op); handled {
			return norm, err
		}
		return op, fmt.Errorf("unknown operation %q", op.Kind)
	}
}

func normalizeSelection(op Step) (Step, error) {
	var err error
	switch op.Kind {
	case "project":
		if len(op.Paths) == 0 {
			err = fmt.Errorf("project needs at least one path")
		}
	case "flatten":
		if len(op.Paths) == 0 {
			err = fmt.Errorf("flatten needs fields (ResolveOperation fills them from the data)")
		} else if !op.Grain.IsRoot() && !lastSegment(op.Grain).IsWildcard() {
			err = fmt.Errorf("row grain %s is not an array path", op.Grain)
		}
	case "scope":
		if op.Mode != "" && op.Mode != "select" {
			err = fmt.Errorf("scope mode %q is not select", op.Mode)
		}
	}
	return op, err
}

func normalizeShape(op Step) (Step, error) {
	var err error
	switch op.Kind {
	case "array-object":
		err = validateArrayKey(op)
	case "object-array":
		if op.Name == "" {
			op.Name = "key"
		}
	case "wrap-object":
		if op.Name == "" {
			op.Name = "value"
		}
	case "hoist":
		err = require(op, op.Field, "a nested object key")
	case "nest":
		if err = require(op, op.Name, "a target object key"); err == nil && len(op.Fields) == 0 {
			err = fmt.Errorf("nest needs at least one field")
		}
	}
	return op, err
}

func validateArrayKey(op Step) error {
	if err := require(op, op.Field, "a key field"); err != nil {
		return err
	}
	path, err := values.ParsePath(op.Field)
	if err == nil && (!path.IsConcrete() || path.IsRoot()) {
		return fmt.Errorf("array-object key field %q must name one value", op.Field)
	}
	return err
}

func require(op Step, value, what string) error {
	if value == "" {
		return fmt.Errorf("%s needs %s", op.Kind, what)
	}
	return nil
}

func normalizeRows(op Step) (Step, error) {
	switch op.Kind {
	case "group":
		return normalizeGroup(op)
	case "rename":
		return op, validateRename(op)
	case "drop":
		return op, require(op, op.Field, "a column")
	case "filter":
		return normalizeFilter(op)
	default:
		return op, nil
	}
}

func normalizeGroup(op Step) (Step, error) {
	if op.Name == "" {
		op.Name = "rows"
	}
	if op.Mode == "" {
		op.Mode = "array"
	}
	err := require(op, op.Field, "a column")
	if err == nil && op.Name == op.Field {
		return op, fmt.Errorf("group column %q and nested column name are the same", op.Field)
	}
	if op.Mode != "array" && op.Mode != "object" {
		return op, fmt.Errorf("group mode %q is not array or object", op.Mode)
	}
	return op, err
}

func validateRename(op Step) error {
	if err := require(op, op.Field, "a column"); err != nil {
		return err
	}
	if err := require(op, op.Name, "a new name"); err != nil {
		return err
	}
	if op.Name == op.Field {
		return fmt.Errorf("rename %q to itself", op.Field)
	}
	return nil
}

func normalizeFilter(op Step) (Step, error) {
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

func lastSegment(p Path) Segment {
	part, _ := p.At(p.Depth() - 1)
	return part
}

// jsonNumber reports whether s is a JSON number literal.
func JSONNumber(s string) (float64, bool) {
	s = strings.TrimSpace(s)
	var n json.Number
	if json.Unmarshal([]byte(s), &n) != nil || s == "" {
		return 0, false
	}
	f, err := n.Float64()
	return f, err == nil
}

func normalizeRestructure(op Step) (Step, bool, error) {
	switch op.Kind {
	case "coalesce":
		return op, true, validateCoalesce(op)
	case "cast":
		return op, true, validateCast(op.Mode)
	case "dedupe":
		if op.Field != "" {
			return op, true, validateFieldPath(op.Kind, op.Field)
		}
		return op, true, nil
	case "unwind":
		if op.Field == "" {
			return op, true, fmt.Errorf("unwind needs field (nested array key or path)")
		}
		return op, true, validateFieldPath(op.Kind, op.Field)
	case "redact", "pivot", "unpivot":
		return normalizeReshape(op)
	}
	return op, false, nil
}

func validateCoalesce(op Step) error {
	if len(op.Fields) == 0 {
		return fmt.Errorf("coalesce needs fields (candidate paths)")
	}
	if op.Name == "" {
		return fmt.Errorf("coalesce needs name (target field)")
	}
	for _, field := range op.Fields {
		if err := validateFieldPath(op.Kind, field); err != nil {
			return err
		}
	}
	return nil
}

func validateFieldPath(kind, field string) error {
	if _, err := values.ParsePath(field); err != nil {
		return fmt.Errorf("%s field %q: %w", kind, field, err)
	}
	return nil
}

func validateCast(mode string) error {
	switch mode {
	case "":
		return fmt.Errorf("cast needs mode (string, number, int, bool, json)")
	case "string", "number", "int", "bool", "json":
		return nil
	default:
		return fmt.Errorf("cast mode %q is not string, number, int, bool or json", mode)
	}
}

func normalizeReshape(op Step) (Step, bool, error) {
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
