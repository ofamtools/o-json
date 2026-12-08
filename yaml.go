package main

import "ofam.dev/o-json/subsystems/formats"

func ParseYAML(raw string) (any, error) {
	value, err := formats.ParseYAML(raw)
	return fromFormatValue(value), legacyFormatError(err)
}

func EncodeYAML(value any) ([]byte, error) {
	return formats.EncodeYAML(toFormatValue(value))
}
