package main

import (
	"bytes"

	"ofam.dev/o-json/subsystems/formats"
	"ofam.dev/o-json/subsystems/values"
)

func operationValue(value any) values.Value {
	return formats.ValueOf(toFormatValue(value))
}

func operationLegacyValue(value values.Value) any {
	return fromFormatValue(formats.NativeValue(value))
}

func encodeOperationJSON(value values.Value) ([]byte, error) {
	raw, err := formats.Encode(values.EncodeInput{Format: "json", Value: value})
	return bytes.TrimSuffix(raw, []byte{'\n'}), err
}

func decodeOperationJSON(raw string) (values.Value, error) {
	value, err := ParseJSON(raw)
	return operationValue(value), err
}
