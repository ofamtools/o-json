package main

import "ofam.dev/o-json/subsystems/formats"

func ParseTOML(raw string) (any, error) {
	value, err := formats.ParseTOML(raw)
	return fromFormatValue(value), legacyFormatError(err)
}

func EncodeTOML(value any) ([]byte, error) {
	return formats.EncodeTOML(toFormatValue(value))
}
