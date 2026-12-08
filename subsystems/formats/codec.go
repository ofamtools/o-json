package formats

import "ofam.dev/o-json/subsystems/values"

type Codec struct{ input values.DecodeInput }

func NewCodec(input values.DecodeInput) Codec { return Codec{input: input} }

func (c Codec) Decode() (values.Decoded, error) {
	value, jsonl, err := (engine{}).decodeRaw(c.input.Raw, c.input.Format)
	return values.NewDecoded(c.input, ValueOf(value), jsonl), err
}
