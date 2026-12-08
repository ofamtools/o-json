package transforms

import (
	"regexp"
	"strings"

	"ofam.dev/o-json/subsystems/values"
)

// defaultRedactKeyRe matches common sensitive field names when redact is called
// without explicit fields or pattern.
var defaultRedactKeyRe = regexp.MustCompile(`(?i)(^|[._-])(password|passwd|secret|token|api[_-]?key|apikey|access[_-]?key|private[_-]?key|authorization|auth[_-]?token|credential|cookie|session[_-]?id|ssn|email)($|[._-])`)

// defaultRedactValRe matches common secret token patterns in string values.
var defaultRedactValRe = regexp.MustCompile(`(?i)(bearer\s+[a-z0-9._~+/=-]{8,}|sk-[a-z0-9]{16,}|gh[pousr]_[a-z0-9]{16,}|xox[baprs]-[a-z0-9-]{10,}|AKIA[0-9A-Z]{16}|[a-z0-9._%+-]+@[a-z0-9.-]+\.[a-z]{2,})`)

func redact(value Value, fields []string, pattern, replacement string) Value {
	p := newRedactPlan(fields, pattern, replacement)
	return p.apply(value)
}

type redactPlan struct {
	replacement string
	custom      *regexp.Regexp
	fields      []*regexp.Regexp
	exact       map[string]bool
	defaults    bool
}

func newRedactPlan(fields []string, pattern, replacement string) redactPlan {
	var customRe *regexp.Regexp
	if pattern != "" {
		customRe, _ = regexp.Compile(pattern)
	}
	var fieldRes []*regexp.Regexp
	fieldExact := map[string]bool{}
	for _, f := range fields {
		f = strings.TrimSpace(f)
		if f == "" {
			continue
		}
		fieldExact[strings.ToLower(f)] = true
		if re, err := regexp.Compile("(?i)" + f); err == nil {
			fieldRes = append(fieldRes, re)
		}
	}
	useDefaults := len(fields) == 0 && customRe == nil

	return redactPlan{replacement: replacement, custom: customRe, fields: fieldRes, exact: fieldExact, defaults: useDefaults}
}

func (p redactPlan) matchesKey(k string) bool {
	if p.exact[strings.ToLower(k)] {
		return true
	}
	for _, re := range p.fields {
		if re.MatchString(k) {
			return true
		}
	}
	if p.custom != nil && p.custom.MatchString(k) {
		return true
	}
	if p.defaults && defaultRedactKeyRe.MatchString(k) {
		return true
	}
	return false
}

func (p redactPlan) apply(v Value) Value {
	switch v.Kind() {
	case values.ObjectKind:
		fields, _ := object(v)
		for i, f := range fields {
			if p.matchesKey(f.Key) {
				fields[i].Value = stringValue(p.replacement)
			} else {
				fields[i].Value = p.apply(f.Value)
			}
		}
		return fields.value()
	case values.ArrayKind:
		items, _ := array(v)
		for i, item := range items {
			items[i] = p.apply(item)
		}
		return arrayValue(items)
	case values.StringKind:
		return p.replaceText(v)
	default:
		return v
	}
}

func (p redactPlan) replaceText(v Value) Value {
	text := scalarText(v)
	if p.custom != nil && p.custom.MatchString(text) {
		return stringValue(p.custom.ReplaceAllString(text, p.replacement))
	}
	if p.defaults && defaultRedactValRe.MatchString(text) {
		return stringValue(defaultRedactValRe.ReplaceAllString(text, p.replacement))
	}
	return v
}
