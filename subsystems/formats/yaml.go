package formats

import (
	"bytes"
	"encoding/json"
	"fmt"
	"strconv"
	"strings"
)

// --- YAML codec (key-order preserving, zero external deps) -------------------

type yamlLine struct {
	num    int
	indent int
	text   string // trimmed of leading indent and trailing comment/spaces
	raw    string // original line without \r\n
}

func (l yamlLine) Number() int  { return l.num }
func (l yamlLine) Indent() int  { return l.indent }
func (l yamlLine) Text() string { return l.text }
func (l yamlLine) Raw() string  { return l.raw }

func (l yamlLine) boundary(indent int) bool {
	return l.text == "..." || l.text == "---" || l.indent < indent
}

// ParseYAML decodes a YAML document into o-json's native value model
// (Object, []any, string, json.Number, bool, nil), preserving mapping key order.
func ParseYAML(raw string) (any, error) {
	lines := tokenizeYAMLLines(raw)
	if len(lines) == 0 {
		return nil, ErrEmpty
	}
	idx := 0
	for idx < len(lines) && (lines[idx].Text() == "---" || lines[idx].Text() == "...") {
		idx++
	}
	if idx >= len(lines) {
		return nil, ErrEmpty
	}
	v, _, err := parseYAMLNode(lines, idx, lines[idx].Indent())
	if err != nil {
		return nil, err
	}
	return v, nil
}

func tokenizeYAMLLines(raw string) []yamlLine {
	rawLines := strings.Split(strings.ReplaceAll(raw, "\r\n", "\n"), "\n")
	var out []yamlLine
	for i, rl := range rawLines {
		indent := 0
		for indent < len(rl) && rl[indent] == ' ' {
			indent++
		}
		trimmed := strings.TrimSpace(stripYAMLComment(rl[indent:]))
		if trimmed == "" {
			continue
		}
		out = append(out, yamlLine{num: i + 1, indent: indent, text: trimmed, raw: rl})
	}
	return out
}

func stripYAMLComment(s string) string {
	index := findYAMLToken(s, '#', func(i int) bool { return i == 0 || yamlHorizontalSpace(s[i-1]) })
	if index >= 0 {
		return s[:index]
	}
	return s
}

func yamlHorizontalSpace(value byte) bool { return value == ' ' || value == '\t' }

func findYAMLToken(s string, token byte, boundary func(int) bool) int {
	for i := 0; i < len(s); i++ {
		switch s[i] {
		case '"':
			i = skipYAMLDoubleQuoted(s, i)
		case '\'':
			i = skipYAMLSingleQuoted(s, i)
		case token:
			if boundary(i) {
				return i
			}
		}
	}
	return -1
}

func skipYAMLDoubleQuoted(s string, start int) int {
	for i := start + 1; i < len(s); i++ {
		switch s[i] {
		case '\\':
			i++
		case '"':
			return i
		}
	}
	return len(s)
}

func skipYAMLSingleQuoted(s string, start int) int {
	for i := start + 1; i < len(s); i++ {
		if s[i] != '\'' {
			continue
		}
		if i+1 >= len(s) || s[i+1] != '\'' {
			return i
		}
		i++
	}
	return len(s)
}

func parseYAMLNode(lines []yamlLine, idx, baseIndent int) (any, int, error) {
	if idx >= len(lines) {
		return nil, idx, nil
	}
	line := lines[idx]
	if line.Text() == "..." || line.Text() == "---" {
		return nil, idx, nil
	}
	if strings.HasPrefix(line.Text(), "[") || strings.HasPrefix(line.Text(), "{") {
		v, err := parseYAMLFlow(line.Text())
		if err != nil {
			return nil, idx, fmt.Errorf("yaml line %d: %w", line.Number(), err)
		}
		return v, idx + 1, nil
	}
	if isYAMLSeqItem(line.Text()) {
		return parseYAMLSeq(lines, idx, line.Indent())
	}
	if _, _, ok := splitYAMLKeyVal(line.Text()); ok {
		return parseYAMLMap(lines, idx, line.Indent())
	}
	v, err := parseYAMLScalar(line.Text())
	if err != nil {
		return nil, idx, fmt.Errorf("yaml line %d: %w", line.Number(), err)
	}
	return v, idx + 1, nil
}

func isYAMLSeqItem(text string) bool {
	return text == "-" || strings.HasPrefix(text, "- ")
}

func parseYAMLSeq(lines []yamlLine, idx, baseIndent int) ([]any, int, error) {
	out := []any{}
	for idx < len(lines) {
		line := lines[idx]
		if line.boundary(baseIndent) || line.Indent() > baseIndent || !isYAMLSeqItem(line.Text()) {
			break
		}
		value, next, err := parseYAMLSequenceItem(lines, idx, baseIndent)
		if err != nil {
			return nil, yamlFailureIndex(idx, next, strings.TrimSpace(line.Text()[1:])), err
		}
		out, idx = append(out, value), next
	}
	return out, idx, nil
}

func parseYAMLSequenceItem(lines []yamlLine, index, baseIndent int) (any, int, error) {
	line := lines[index]
	rest := strings.TrimSpace(line.Text()[1:])
	switch {
	case rest == "":
		next := index + 1
		if next < len(lines) && lines[next].Indent() > baseIndent {
			return parseYAMLNode(lines, next, lines[next].Indent())
		}
		return nil, next, nil
	case isBlockScalarHeader(rest):
		value, next := parseYAMLBlockScalar(lines, index, baseIndent, rest)
		return value, next, nil
	}
	if _, _, mapping := splitYAMLKeyVal(rest); mapping {
		return parseYAMLSequenceMapping(lines, index, rest)
	}
	return parseYAMLInline(line, index, rest)
}

func parseYAMLSequenceMapping(lines []yamlLine, index int, text string) (any, int, error) {
	line := lines[index]
	indent := line.Indent() + 2
	synthetic := yamlLine{num: line.Number(), indent: indent, text: text, raw: strings.Repeat(" ", indent) + text}
	sub := make([]yamlLine, 1, len(lines)-index)
	sub[0] = synthetic
	for _, following := range lines[index+1:] {
		if following.boundary(indent) {
			break
		}
		sub = append(sub, following)
	}
	object, count, err := parseYAMLMap(sub, 0, indent)
	return object, index + count, err
}

func parseYAMLMap(lines []yamlLine, idx, baseIndent int) (Object, int, error) {
	out := Object{}
	for idx < len(lines) {
		line := lines[idx]
		if line.boundary(baseIndent) {
			break
		}
		if line.Indent() > baseIndent {
			return nil, idx, fmt.Errorf("yaml line %d: unexpected indentation", line.Number())
		}
		if isYAMLSeqItem(line.Text()) {
			break
		}
		key, text, ok := splitYAMLKeyVal(line.Text())
		if !ok {
			return nil, idx, fmt.Errorf("yaml line %d: expected key: value, got %q", line.Number(), line.Text())
		}
		value, next, err := parseYAMLMappingValue(lines, idx, baseIndent, text)
		if err != nil {
			return nil, yamlFailureIndex(idx, next, text), err
		}
		out, idx = out.set(key, value), next
	}
	return out, idx, nil
}

func yamlFailureIndex(current, next int, text string) int {
	if text == "" {
		return current + 1
	}
	return min(current, next)
}

func parseYAMLMappingValue(lines []yamlLine, idx, baseIndent int, text string) (any, int, error) {
	switch {
	case text == "":
		next := idx + 1
		if next >= len(lines) {
			return nil, next, nil
		}
		line := lines[next]
		if line.Indent() > baseIndent {
			return parseYAMLNode(lines, next, line.Indent())
		}
		if line.Indent() == baseIndent && isYAMLSeqItem(line.Text()) {
			return parseYAMLSeq(lines, next, baseIndent)
		}
		return nil, next, nil
	case isBlockScalarHeader(text):
		value, next := parseYAMLBlockScalar(lines, idx, baseIndent, text)
		return value, next, nil
	default:
		return parseYAMLInline(lines[idx], idx, text)
	}
}

func parseYAMLInline(line yamlLine, index int, text string) (any, int, error) {
	parse := parseYAMLScalar
	if strings.HasPrefix(text, "[") || strings.HasPrefix(text, "{") {
		parse = parseYAMLFlow
	}
	value, err := parse(text)
	if err != nil {
		return nil, index, fmt.Errorf("yaml line %d: %w", line.Number(), err)
	}
	return value, index + 1, nil
}

func isBlockScalarHeader(s string) bool {
	return s == "|" || s == "|-" || s == "|+" || s == ">" || s == ">-" || s == ">+"
}

func parseYAMLBlockScalar(lines []yamlLine, idx, parentIndent int, header string) (string, int) {
	folded := strings.HasPrefix(header, ">")
	chompStrip := strings.HasSuffix(header, "-")
	idx++
	if idx >= len(lines) || lines[idx].Indent() <= parentIndent {
		return "", idx
	}
	blockIndent := lines[idx].Indent()
	var parts []string
	prevLineNum := lines[idx].Number() - 1
	for idx < len(lines) && lines[idx].Indent() >= blockIndent {
		for gap := lines[idx].Number() - prevLineNum - 1; gap > 0; gap-- {
			parts = append(parts, "")
		}
		raw := lines[idx].Raw()
		if len(raw) >= blockIndent {
			parts = append(parts, raw[blockIndent:])
		} else {
			parts = append(parts, "")
		}
		prevLineNum = lines[idx].Number()
		idx++
	}
	var out string
	if folded {
		out = strings.Join(parts, " ")
	} else {
		out = strings.Join(parts, "\n")
	}
	if !chompStrip && out != "" {
		out += "\n"
	}
	return out, idx
}

func splitYAMLKeyVal(s string) (key, val string, ok bool) {
	index := findYAMLToken(s, ':', func(i int) bool { return i+1 == len(s) || yamlHorizontalSpace(s[i+1]) })
	if index < 0 || strings.TrimSpace(s[:index]) == "" {
		return "", "", false
	}
	key, err := unquoteYAMLKey(strings.TrimSpace(s[:index]))
	if err != nil {
		return "", "", false
	}
	return key, strings.TrimSpace(s[index+1:]), true
}

func unquoteYAMLKey(s string) (string, error) {
	if len(s) >= 2 && s[0] == '"' && s[len(s)-1] == '"' {
		var out string
		if err := json.Unmarshal([]byte(s), &out); err != nil {
			return "", err
		}
		return out, nil
	}
	if len(s) >= 2 && s[0] == '\'' && s[len(s)-1] == '\'' {
		return strings.ReplaceAll(s[1:len(s)-1], "''", "'"), nil
	}
	return s, nil
}

func parseYAMLScalar(s string) (any, error) {
	s = strings.TrimSpace(s)
	switch s {
	case "", "~", "null", "Null", "NULL":
		return nil, nil
	case "true", "True", "TRUE":
		return true, nil
	case "false", "False", "FALSE":
		return false, nil
	}
	if yamlQuoted(s) {
		return unquoteYAMLKey(s)
	}
	if _, ok := NumberLiteral(s); ok {
		return json.Number(s), nil
	}
	return s, nil
}

func yamlQuoted(s string) bool {
	return len(s) >= 2 && (s[0] == '"' || s[0] == '\'') && s[0] == s[len(s)-1]
}

func parseYAMLFlow(s string) (any, error) {
	s = strings.TrimSpace(s)
	if v, err := ParseJSON(s); err == nil {
		return v, nil
	}
	p := &flowParser{s: s}
	return p.parseComplete()
}

type flowParser struct {
	s string
	i int
}

func (p *flowParser) parseComplete() (any, error) {
	v, err := p.parseVal()
	if err != nil {
		return nil, err
	}
	p.skipWS()
	if p.i < len(p.s) {
		return nil, fmt.Errorf("unexpected trailing %q", p.s[p.i:])
	}
	return v, nil
}

func (p *flowParser) skipWS() {
	for p.i < len(p.s) && (p.s[p.i] == ' ' || p.s[p.i] == '\t' || p.s[p.i] == '\n' || p.s[p.i] == '\r') {
		p.i++
	}
}

func (p *flowParser) parseVal() (any, error) {
	p.skipWS()
	if p.i >= len(p.s) {
		return nil, fmt.Errorf("unexpected end of flow value")
	}
	switch p.s[p.i] {
	case '[':
		return p.parseArr()
	case '{':
		return p.parseObj()
	case '"':
		return p.parseDoubleQuote()
	case '\'':
		return p.parseSingleQuote()
	default:
		start := p.i
		for p.i < len(p.s) && !strings.ContainsRune(",]}:", rune(p.s[p.i])) {
			p.i++
		}
		return parseYAMLScalar(strings.TrimSpace(p.s[start:p.i]))
	}
}

func (p *flowParser) parseArr() ([]any, error) {
	p.i++ // '['
	out := []any{}
	for {
		p.skipWS()
		if p.i >= len(p.s) {
			return nil, fmt.Errorf("unclosed [")
		}
		if p.s[p.i] == ']' {
			p.i++
			return out, nil
		}
		v, err := p.parseVal()
		if err != nil {
			return nil, err
		}
		out = append(out, v)
		p.skipWS()
		if p.i < len(p.s) && p.s[p.i] == ',' {
			p.i++
		} else if p.i >= len(p.s) || p.s[p.i] != ']' {
			return nil, fmt.Errorf("expected , or ] in flow array")
		}
	}
}

func (p *flowParser) parseObj() (Object, error) {
	p.i++ // '{'
	out := Object{}
	for {
		p.skipWS()
		if p.i >= len(p.s) {
			return nil, fmt.Errorf("unclosed {")
		}
		if p.s[p.i] == '}' {
			p.i++
			return out, nil
		}
		key, err := p.parseKey()
		if err != nil {
			return nil, err
		}
		p.skipWS()
		if p.i >= len(p.s) || p.s[p.i] != ':' {
			return nil, fmt.Errorf("expected : after key %q", key)
		}
		p.i++
		v, err := p.parseVal()
		if err != nil {
			return nil, err
		}
		out = out.set(key, v)
		p.skipWS()
		if p.i < len(p.s) && p.s[p.i] == ',' {
			p.i++
		} else if p.i >= len(p.s) || p.s[p.i] != '}' {
			return nil, fmt.Errorf("expected , or } in flow object")
		}
	}
}

func (p *flowParser) parseKey() (string, error) {
	switch p.s[p.i] {
	case '"':
		return p.parseDoubleQuote()
	case '\'':
		return p.parseSingleQuote()
	}
	start := p.i
	for p.i < len(p.s) && !strings.ContainsRune(":},", rune(p.s[p.i])) {
		p.i++
	}
	return strings.TrimSpace(p.s[start:p.i]), nil
}

func (p *flowParser) parseDoubleQuote() (string, error) {
	start := p.i
	p.i++
	for p.i < len(p.s) && p.s[p.i] != '"' {
		if p.s[p.i] == '\\' {
			p.i++
		}
		p.i++
	}
	if p.i >= len(p.s) {
		return "", fmt.Errorf("unclosed double quote")
	}
	p.i++
	var out string
	if err := json.Unmarshal([]byte(p.s[start:p.i]), &out); err != nil {
		return "", err
	}
	return out, nil
}

func (p *flowParser) parseSingleQuote() (string, error) {
	p.i++ // '\''
	var b strings.Builder
	for p.i < len(p.s) {
		if p.s[p.i] == '\'' {
			if p.i+1 < len(p.s) && p.s[p.i+1] == '\'' {
				b.WriteByte('\'')
				p.i += 2
				continue
			}
			p.i++
			return b.String(), nil
		}
		b.WriteByte(p.s[p.i])
		p.i++
	}
	return "", fmt.Errorf("unclosed single quote")
}

// EncodeYAML renders v as clean 2-space indented YAML, preserving key order.
func EncodeYAML(v any) ([]byte, error) {
	var b bytes.Buffer
	writeYAML(&b, v, 0, false)
	if b.Len() == 0 || b.Bytes()[b.Len()-1] != '\n' {
		b.WriteByte('\n')
	}
	return b.Bytes(), nil
}

func writeYAML(b *bytes.Buffer, v any, indent int, inlineFirst bool) {
	switch t := v.(type) {
	case nil:
		b.WriteString("null\n")
	case bool:
		b.WriteString(strconv.FormatBool(t) + "\n")
	case json.Number:
		b.WriteString(string(t) + "\n")
	case string:
		writeYAMLString(b, t, indent)
	case Object:
		writeYAMLObject(b, t, indent, inlineFirst)
	case []any:
		writeYAMLArray(b, t, indent, inlineFirst)
	default:
		b.WriteString(yamlScalar(fmt.Sprint(t)) + "\n")
	}
}

func writeYAMLObject(b *bytes.Buffer, object Object, indent int, inlineFirst bool) {
	if len(object) == 0 {
		b.WriteString("{}\n")
		return
	}
	pad := strings.Repeat(" ", indent)
	for i, field := range object {
		if i > 0 || !inlineFirst {
			b.WriteString(pad)
		}
		b.WriteString(yamlKey(field.Key()) + ":")
		writeYAMLFieldValue(b, field.Value(), indent+2)
	}
}

func writeYAMLFieldValue(b *bytes.Buffer, value any, indent int) {
	switch v := value.(type) {
	case Object:
		if len(v) == 0 {
			b.WriteString(" {}\n")
			return
		}
	case []any:
		if len(v) == 0 {
			b.WriteString(" []\n")
			return
		}
	default:
		b.WriteByte(' ')
		writeYAML(b, value, indent, true)
		return
	}
	b.WriteByte('\n')
	writeYAML(b, value, indent, false)
}

func writeYAMLArray(b *bytes.Buffer, array []any, indent int, inlineFirst bool) {
	if len(array) == 0 {
		b.WriteString("[]\n")
		return
	}
	pad := strings.Repeat(" ", indent)
	for i, element := range array {
		if i > 0 || !inlineFirst {
			b.WriteString(pad)
		}
		writeYAMLSequenceValue(b, element, indent+2)
	}
}

func writeYAMLSequenceValue(b *bytes.Buffer, value any, indent int) {
	if array, ok := value.([]any); ok {
		if len(array) == 0 {
			b.WriteString("- []\n")
			return
		}
		b.WriteString("-\n")
		writeYAML(b, value, indent, false)
		return
	}
	b.WriteString("- ")
	writeYAML(b, value, indent, true)
}

func writeYAMLString(b *bytes.Buffer, s string, indent int) {
	if strings.Contains(s, "\n") && !strings.ContainsAny(s, "\r\x00") {
		chomp := "|-"
		body := s
		if strings.HasSuffix(s, "\n") && !strings.HasSuffix(s, "\n\n") {
			chomp = "|"
			body = strings.TrimSuffix(s, "\n")
		}
		b.WriteString(chomp + "\n")
		pad := strings.Repeat(" ", indent)
		for _, line := range strings.Split(body, "\n") {
			if line == "" {
				b.WriteByte('\n')
			} else {
				b.WriteString(pad + line + "\n")
			}
		}
		return
	}
	b.WriteString(yamlScalar(s) + "\n")
}

func yamlKey(k string) string {
	if needsYAMLQuote(k) || strings.ContainsAny(k, " \t:") {
		return QuoteString(k)
	}
	return k
}

func yamlScalar(s string) string {
	if needsYAMLQuote(s) {
		return QuoteString(s)
	}
	return s
}

func needsYAMLQuote(s string) bool {
	switch s {
	case "", "null", "~", "Null", "NULL", "true", "false", "True", "False", "TRUE", "FALSE":
		return true
	}
	if _, ok := NumberLiteral(s); ok {
		return true
	}
	if yamlHorizontalSpace(s[0]) || yamlHorizontalSpace(s[len(s)-1]) {
		return true
	}
	if strings.ContainsRune("-?:,[]{}#&*!|>'\"%@`", rune(s[0])) {
		return true
	}
	for _, r := range s {
		if r < 0x20 || r == 0x7f {
			return true
		}
	}
	return strings.Contains(s, ": ") || strings.Contains(s, " #") || strings.HasSuffix(s, ":")
}
