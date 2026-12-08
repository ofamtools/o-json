package formats

// Field is one key and value of an ordered JSON object.
type Field struct {
	key   string
	value any
}

func NewField(key string, value any) Field { return Field{key: key, value: value} }

func (f Field) Key() string { return f.key }

func (f Field) Value() any { return f.value }

// Object is a JSON object that keeps its key order. Duplicate keys in the
// source keep the first position and the last value, as jq does.
type Object []Field

// MarshalJSON writes the object in key order.
func (o Object) MarshalJSON() ([]byte, error) { return FormatJSON(o, false) }

// Get returns the value of key.
func (o Object) Get(key string) (any, bool) {
	for _, f := range o {
		if f.Key() == key {
			return f.Value(), true
		}
	}
	return nil, false
}

// set returns a copy of o with key set, appended when new.
func (o Object) set(key string, v any) Object {
	out := make(Object, len(o), len(o)+1)
	copy(out, o)
	for i := range out {
		if out[i].Key() == key {
			out[i] = NewField(key, v)
			return out
		}
	}
	return append(out, NewField(key, v))
}

// CloneNative detaches the ordered slices used by codec consumers.
func CloneNative(value any) any {
	switch value := value.(type) {
	case Object:
		clone := make(Object, len(value))
		for i, field := range value {
			clone[i] = NewField(field.Key(), CloneNative(field.Value()))
		}
		return clone
	case []any:
		clone := make([]any, len(value))
		for i, item := range value {
			clone[i] = CloneNative(item)
		}
		return clone
	default:
		return value
	}
}
