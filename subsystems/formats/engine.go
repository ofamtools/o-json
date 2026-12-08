package formats

import (
	"errors"
	"fmt"
	"strings"

	"ofam.dev/o-json/ext/jsonc"
)

type engine struct{}

func normalizeJSONC(raw string) string { return string(jsonc.Normalize([]byte(raw))) }

// StripJSONC exposes the cleaned coordinate space used by the JSONC codec.
func StripJSONC(raw string) string { return normalizeJSONC(raw) }

func decodeAuto(raw string) (any, bool, error) {
	value, err := ParseJSON(raw)
	if err == nil || errors.Is(err, ErrEmpty) {
		return value, false, err
	}
	if !strings.Contains(strings.TrimSpace(raw), "\n") {
		return nil, false, err
	}
	value, lineErr := parseJSONLines(raw, err)
	if lineErr == nil {
		return value, true, nil
	}
	if ErrorOffset(lineErr, raw) > ErrorOffset(err, raw) {
		err = lineErr
	}
	return nil, false, err
}

func (engine) decodeRaw(raw, format string) (any, bool, error) {
	formatKey := NormalizeFormat(format)
	if formatKey == "" {
		return decodeAuto(raw)
	}
	codec, ok := codecs[formatKey]
	if ok && codec.CanDecode() {
		value, err := codec.Decode(raw)
		return value, formatKey == "jsonl", err
	}
	return nil, false, fmt.Errorf("unknown input format %q (use %s)", format, strings.Join(InputFormats(), ", "))
}
