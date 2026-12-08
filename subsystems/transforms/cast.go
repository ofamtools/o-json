package transforms

import (
	"encoding/json"
	"fmt"
	"math"
	"strconv"
	"strings"

	"ofam.dev/o-json/subsystems/values"
)

func (e evaluator) cast(v Value, op Step) (Value, error) {
	if !op.Path.IsRoot() {
		return e.castAt(v, op.Path, op.Mode)
	}
	if op.Field != "" {
		return eachRow(v, func(o Object) (Object, error) {
			current, exists := o.get(op.Field)
			if !exists {
				return o, nil
			}
			value, err := e.castValue(current, op.Mode)
			if err != nil {
				return nil, fmt.Errorf("cast %q: %w", op.Field, err)
			}
			return o.set(op.Field, value), nil
		})
	}
	if items, ok := array(v); ok {
		for i, item := range items {
			value, err := e.castValue(item, op.Mode)
			if err != nil {
				return Value{}, fmt.Errorf("cast[%d]: %w", i, err)
			}
			items[i] = value
		}
		return arrayValue(items), nil
	}
	return e.castValue(v, op.Mode)
}

func (e evaluator) castAt(v Value, path Path, mode string) (Value, error) {
	part, ok := path.At(0)
	if !ok {
		return e.castValue(v, mode)
	}
	rest := slicePath(path, 1)
	cast := func(child Value) (Value, error) {
		out, err := e.castAt(child, rest, mode)
		if err != nil {
			return Value{}, fmt.Errorf("cast %s: %w", path, err)
		}
		return out, nil
	}
	return mapExisting(v, part, cast)
}

// mapExisting applies a cast to existing keys or array members.
func mapExisting(v Value, part Segment, cast func(Value) (Value, error)) (Value, error) {
	if items, ok := array(v); ok && part.Kind() != values.SegmentKey {
		index, indexed := part.Index()
		for i, current := range items {
			if indexed && i != index {
				continue
			}
			value, err := cast(current)
			if err != nil {
				return Value{}, err
			}
			items[i] = value
		}
		return arrayValue(items), nil
	}
	if fields, ok := object(v); ok {
		if key, keyed := part.Key(); keyed {
			if child, found := fields.get(key); found {
				value, err := cast(child)
				return fields.set(key, value).value(), err
			}
		}
	}
	return v, nil
}

func (e evaluator) castValue(v Value, mode string) (Value, error) {
	if v.Kind() == values.NullKind {
		return v, nil
	}
	scalar, _ := v.Scalar()
	switch mode {
	case "json":
		s := scalar.String()
		if v.Kind() != values.StringKind {
			return Value{}, fmt.Errorf("cannot cast %s to json (a string is needed)", typeName(v))
		}
		out, err := e.json.Decode(s)
		if err != nil {
			return Value{}, fmt.Errorf("cannot cast %q to json: %w", s, err)
		}
		return out, nil
	case "string":
		return stringValue(e.stringify(v)), nil
	case "number":
		return castNumber(v)
	case "int":
		return castInt(v)
	case "bool":
		return castBool(v)
	}
	return Value{}, fmt.Errorf("unknown cast mode %q", mode)
}

func scalarText(v Value) string {
	scalar, _ := v.Scalar()
	if v.Kind() == values.NumberKind {
		return scalar.Number().String()
	}
	return scalar.String()
}

func castNumber(v Value) (Value, error) {
	scalar, _ := v.Scalar()
	switch v.Kind() {
	case values.NumberKind:
		return v, nil
	case values.BoolKind:
		if scalar.Bool() {
			return numberValue(json.Number("1")), nil
		}
		return numberValue(json.Number("0")), nil
	case values.StringKind:
		s := strings.TrimSpace(scalar.String())
		if s == "" {
			return Value{}, nil
		}
		f, err := strconv.ParseFloat(s, 64)
		if err != nil || math.IsNaN(f) || math.IsInf(f, 0) {
			return Value{}, fmt.Errorf("cannot cast %q to number", scalar.String())
		}
		if _, ok := JSONNumber(s); ok {
			return numberValue(json.Number(s)), nil
		}
		return numberValue(json.Number(strconv.FormatFloat(f, 'f', -1, 64))), nil
	default:
		return Value{}, fmt.Errorf("cannot cast %s to number", typeName(v))
	}
}

func castInt(v Value) (Value, error) {
	scalar, _ := v.Scalar()
	switch v.Kind() {
	case values.NumberKind:
		if i, err := scalar.Number().Int64(); err == nil {
			return numberValue(json.Number(strconv.FormatInt(i, 10))), nil
		}
		f, err := scalar.Number().Float64()
		if err != nil {
			return Value{}, fmt.Errorf("cannot cast %q to int", scalarText(v))
		}
		return numberValue(json.Number(strconv.FormatInt(int64(f), 10))), nil
	case values.BoolKind:
		if scalar.Bool() {
			return numberValue(json.Number("1")), nil
		}
		return numberValue(json.Number("0")), nil
	case values.StringKind:
		s := strings.TrimSpace(scalar.String())
		if s == "" {
			return Value{}, nil
		}
		if i, err := strconv.ParseInt(s, 10, 64); err == nil {
			return numberValue(json.Number(strconv.FormatInt(i, 10))), nil
		}
		f, err := strconv.ParseFloat(s, 64)
		if err != nil || math.IsNaN(f) || math.IsInf(f, 0) {
			return Value{}, fmt.Errorf("cannot cast %q to int", scalarText(v))
		}
		return numberValue(json.Number(strconv.FormatInt(int64(f), 10))), nil
	default:
		return Value{}, fmt.Errorf("cannot cast %s to int", typeName(v))
	}
}

func castBool(v Value) (Value, error) {
	scalar, _ := v.Scalar()
	switch v.Kind() {
	case values.BoolKind:
		return v, nil
	case values.NumberKind:
		f, err := scalar.Number().Float64()
		return boolValue(err == nil && f != 0), nil
	case values.StringKind:
		switch strings.ToLower(strings.TrimSpace(scalar.String())) {
		case "true", "1", "yes", "y", "on":
			return boolValue(true), nil
		case "false", "0", "no", "n", "off", "":
			return boolValue(false), nil
		default:
			return Value{}, fmt.Errorf("cannot cast %q to bool", scalar.String())
		}
	default:
		return Value{}, fmt.Errorf("cannot cast %s to bool", typeName(v))
	}
}
