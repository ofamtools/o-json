package values

// DecodeInput identifies the raw input and selected codec. Empty format
// chooses JSON and then JSONL.
type DecodeInput struct {
	Raw    string
	Format string
}

type Decoded struct {
	input DecodeInput
	value Value
	jsonl bool
}

func NewDecoded(input DecodeInput, value Value, jsonl bool) Decoded {
	return Decoded{input: input, value: value, jsonl: jsonl}
}

func (d Decoded) Raw() string    { return d.input.Raw }
func (d Decoded) Format() string { return d.input.Format }
func (d Decoded) Value() Value   { return d.value }
func (d Decoded) JSONL() bool    { return d.jsonl }

// EncodeInput binds a value or a resolved relation to its output codec.
type EncodeInput struct {
	Value    Value
	Relation *Relation
	Format   string
	Pretty   bool
}
