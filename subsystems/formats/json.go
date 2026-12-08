package formats

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"strconv"
	"strings"
	"unicode/utf8"
)

// ErrEmpty reports a document with no JSON value in it.
var ErrEmpty = errors.New("empty document")

// ParseError locates a syntax error. Line and Col are 1-based.
type ParseError struct {
	offset, line, col int
	message           string
}

func (e *ParseError) Error() string {
	return fmt.Sprintf("invalid JSON at line %d, col %d: %s", e.line, e.col, e.message)
}

func (e *ParseError) Offset() int     { return e.offset }
func (e *ParseError) Line() int       { return e.line }
func (e *ParseError) Column() int     { return e.col }
func (e *ParseError) Message() string { return e.message }

func parseErr(raw string, off int64, err error) error {
	if errors.Is(err, io.ErrUnexpectedEOF) || errors.Is(err, io.EOF) {
		off, err = int64(len(raw)), errors.New("incomplete JSON")
	}
	var se *json.SyntaxError
	if errors.As(err, &se) {
		off = se.Offset
	}
	if off > int64(len(raw)) {
		off = int64(len(raw))
	}
	head := raw[:off]
	line := strings.Count(head, "\n") + 1
	col := utf8.RuneCountInString(head[strings.LastIndexByte(head, '\n')+1:]) + 1
	return &ParseError{offset: int(off), line: line, col: col, message: err.Error()}
}

// ParseValues decodes every top-level JSON value in raw (one for a JSON
// document, several for JSONL or a value stream).
func ParseValues(raw string) ([]any, error) {
	dec := json.NewDecoder(strings.NewReader(raw))
	dec.UseNumber()
	var out []any
	for {
		v, err := decodeValue(dec)
		if err == io.EOF {
			if len(out) == 0 {
				return nil, ErrEmpty
			}
			return out, nil
		}
		if err != nil {
			return out, parseErr(raw, dec.InputOffset(), err)
		}
		out = append(out, v)
	}
}

// ParseJSON decodes exactly one JSON value. Anything after it is an error.
func ParseJSON(raw string) (any, error) {
	vs, err := ParseValues(raw)
	if err != nil {
		return nil, err
	}
	if len(vs) > 1 {
		dec := json.NewDecoder(strings.NewReader(raw))
		_, _ = decodeValue(dec)
		return nil, parseErr(raw, dec.InputOffset(), errors.New("unexpected data after the JSON value"))
	}
	return vs[0], nil
}

// ParseDocument decodes a JSON document or a JSONL stream. A stream of more
// than one value becomes an array of the values.
func ParseDocument(raw string) (any, error) {
	if v, err := ParseJSON(raw); err == nil {
		return v, nil
	} else if errors.Is(err, ErrEmpty) {
		return nil, err
	} else if !strings.Contains(strings.TrimSpace(raw), "\n") {
		return nil, err
	} else {
		return parseJSONLines(raw, err)
	}
}

func decodeValue(dec *json.Decoder) (any, error) {
	tok, err := dec.Token()
	if err != nil {
		return nil, err
	}
	switch t := tok.(type) {
	case json.Delim:
		if t == '[' {
			arr := []any{}
			for dec.More() {
				v, err := decodeValue(dec)
				if err != nil {
					return nil, eofIsUnexpected(err)
				}
				arr = append(arr, v)
			}
			_, err := dec.Token()
			return arr, eofIsUnexpected(err)
		}
		obj := Object{}
		var idx map[string]int
		for dec.More() {
			kt, err := dec.Token()
			if err != nil {
				return nil, eofIsUnexpected(err)
			}
			key, _ := kt.(string)
			v, err := decodeValue(dec)
			if err != nil {
				return nil, eofIsUnexpected(err)
			}
			if idx == nil {
				idx = map[string]int{}
			}
			if i, dup := idx[key]; dup {
				obj[i] = NewField(key, v)
				continue
			}
			idx[key] = len(obj)
			obj = append(obj, NewField(key, v))
		}
		_, err := dec.Token()
		return obj, eofIsUnexpected(err)
	}
	return tok, nil
}

func eofIsUnexpected(err error) error {
	if err == io.EOF {
		return io.ErrUnexpectedEOF
	}
	return err
}

// FormatJSON writes v compactly or indented by two spaces (jq style).
func FormatJSON(v any, pretty bool) ([]byte, error) {
	var b bytes.Buffer
	if err := writeJSON(&b, v, pretty, ""); err != nil {
		return nil, err
	}
	return b.Bytes(), nil
}

func writeJSON(b *bytes.Buffer, v any, pretty bool, ind string) error {
	switch t := v.(type) {
	case nil:
		b.WriteString("null")
	case bool:
		b.WriteString(strconv.FormatBool(t))
	case json.Number:
		b.WriteString(string(t))
	case string:
		writeString(b, t)
	case Object:
		return writeJSONObject(b, t, pretty, ind)
	case []any:
		return writeJSONArray(b, t, pretty, ind)
	default:
		return writeMarshaledJSON(b, v, pretty, ind)
	}
	return nil
}

func writeJSONNewline(b *bytes.Buffer, pretty bool, indent string) {
	if pretty {
		b.WriteString("\n" + indent)
	}
}

func writeJSONObject(b *bytes.Buffer, object Object, pretty bool, indent string) error {
	b.WriteByte('{')
	nested := indent + "  "
	for i, field := range object {
		if i > 0 {
			b.WriteByte(',')
		}
		writeJSONNewline(b, pretty, nested)
		writeString(b, field.Key())
		b.WriteByte(':')
		if pretty {
			b.WriteByte(' ')
		}
		if err := writeJSON(b, field.Value(), pretty, nested); err != nil {
			return err
		}
	}
	if len(object) > 0 {
		writeJSONNewline(b, pretty, indent)
	}
	b.WriteByte('}')
	return nil
}

func writeJSONArray(b *bytes.Buffer, array []any, pretty bool, indent string) error {
	b.WriteByte('[')
	nested := indent + "  "
	for i, element := range array {
		if i > 0 {
			b.WriteByte(',')
		}
		writeJSONNewline(b, pretty, nested)
		if err := writeJSON(b, element, pretty, nested); err != nil {
			return err
		}
	}
	if len(array) > 0 {
		writeJSONNewline(b, pretty, indent)
	}
	b.WriteByte(']')
	return nil
}

func writeMarshaledJSON(b *bytes.Buffer, value any, pretty bool, indent string) error {
	raw, err := json.Marshal(value)
	if err != nil {
		return err
	}
	if pretty {
		var indented bytes.Buffer
		if err := json.Indent(&indented, raw, indent, "  "); err == nil {
			raw = indented.Bytes()
		}
	}
	b.Write(raw)
	return nil
}

// writeString escapes like jq: quotes, backslash, control characters and DEL.
func writeString(b *bytes.Buffer, s string) {
	b.WriteByte('"')
	for _, r := range strings.ToValidUTF8(s, "�") {
		switch {
		case r == '"' || r == '\\':
			b.WriteByte('\\')
			b.WriteRune(r)
		case r == '\n':
			b.WriteString(`\n`)
		case r == '\t':
			b.WriteString(`\t`)
		case r == '\r':
			b.WriteString(`\r`)
		case r == '\b':
			b.WriteString(`\b`)
		case r == '\f':
			b.WriteString(`\f`)
		case r < 0x20 || r == 0x7f:
			fmt.Fprintf(b, `\u%04x`, r)
		default:
			b.WriteRune(r)
		}
	}
	b.WriteByte('"')
}

// parseJSONLStrict reads one JSON value per nonblank line, always returning
// an array, even when the input contains a single line.
func parseJSONLStrict(raw string) ([]any, error) {
	return parseJSONLines(raw, nil)
}

// Auto decoding reports the original multiline JSON error when the first
// nonblank line fails. Explicit JSONL always reports the line's own error.
func parseJSONLines(raw string, firstError error) ([]any, error) {
	var out []any
	start := 0
	for line := range strings.SplitSeq(raw, "\n") {
		text := strings.TrimRight(line, "\r")
		if strings.TrimSpace(text) != "" {
			value, err := ParseJSON(text)
			if err != nil {
				if len(out) == 0 && firstError != nil {
					return nil, firstError
				}
				return nil, locateLineError(raw, start, err)
			}
			out = append(out, value)
		}
		start += len(line) + 1
	}
	if len(out) == 0 {
		return nil, ErrEmpty
	}
	return out, nil
}

func locateLineError(raw string, start int, err error) error {
	var pe *ParseError
	if errors.As(err, &pe) {
		return parseErr(raw, int64(start+pe.Offset()), errors.New(pe.Message()))
	}
	return err
}

// ErrorOffset returns the parser-reported byte offset, or -1 when unknown.
func ErrorOffset(err error, raw string) int {
	var se *json.SyntaxError
	var pe *ParseError
	switch {
	case errors.As(err, &pe):
		return min(max(pe.Offset(), 0), len(raw))
	case errors.As(err, &se):
		return min(max(int(se.Offset), 0), len(raw))
	case errors.Is(err, io.ErrUnexpectedEOF):
		return len(raw)
	default:
		return -1
	}
}

// QuoteString uses the same escaping as the ordered JSON writer.
func QuoteString(value string) string {
	var b bytes.Buffer
	writeString(&b, value)
	return b.String()
}

// NumberLiteral verifies the conversion used by the YAML and TOML codecs.
func NumberLiteral(text string) (float64, bool) {
	text = strings.TrimSpace(text)
	var number json.Number
	if text == "" || json.Unmarshal([]byte(text), &number) != nil {
		return 0, false
	}
	result, err := number.Float64()
	return result, err == nil
}
