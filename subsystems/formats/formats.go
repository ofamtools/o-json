// Package formats decodes and encodes ordered document values and relations.
package formats

import "ofam.dev/o-json/subsystems/values"

type Formats struct{}

func New() Formats { return Formats{} }

func (Formats) Decode(input values.DecodeInput) (values.Decoded, error) {
	return NewCodec(input).Decode()
}

func (Formats) Encode(input values.EncodeInput) ([]byte, error) {
	return NewExportPlan(input).Encode()
}

func Decode(input values.DecodeInput) (values.Decoded, error) { return NewCodec(input).Decode() }
func Encode(input values.EncodeInput) ([]byte, error)         { return NewExportPlan(input).Encode() }
