package readers

import (
	"strings"

	"ofam.dev/o-json/subsystems/values"
)

func (p Profile) extract(cur, parent values.Value, entry EntryData, rule ReaderEmitRule) (EntryData, bool) {
	getStr := func(field string) string {
		for _, expr := range rule.Extract[field] {
			val, ok := p.selectors[expr].resolve(cur, parent)
			if ok && !emptyValue(val) {
				if text := extractTextValue(p.encode, val); strings.TrimSpace(text) != "" {
					return text
				}
			}
		}
		return ""
	}
	entry.Role = strings.ToLower(strings.TrimSpace(getStr("role")))
	entry.Kind = strings.ToLower(strings.TrimSpace(getStr("kind")))
	entry.Timestamp = getStr("timestamp")
	entry.Model = getStr("model")
	entry.Text = getStr("text")
	entry.Thinking = getStr("thinking")
	entry.ToolCallID = getStr("toolCallId")
	entry.ToolName = getStr("toolName")
	entry.ToolInput = p.firstValue(cur, parent, rule.Extract["toolInput"])
	entry.ToolOutput = getStr("toolOutput")
	if len(rule.RequireAny) == 0 {
		return entry, true
	}
	for _, field := range rule.RequireAny {
		if entryFieldNonEmpty(entry, field) {
			return entry, true
		}
	}
	return EntryData{}, false
}

func (p Profile) firstValue(cur, parent values.Value, exprs []string) values.Value {
	for _, expr := range exprs {
		val, ok := p.selectors[expr].resolve(cur, parent)
		if ok && !emptyValue(val) {
			return val
		}
	}
	return values.Value{}
}

func entryFieldNonEmpty(e EntryData, field string) bool {
	switch field {
	case "text":
		return strings.TrimSpace(e.Text) != ""
	case "thinking":
		return strings.TrimSpace(e.Thinking) != ""
	case "toolName":
		return strings.TrimSpace(e.ToolName) != ""
	case "toolInput":
		return !emptyValue(e.ToolInput)
	case "toolOutput":
		return strings.TrimSpace(e.ToolOutput) != ""
	case "role":
		return e.Role != ""
	case "kind":
		return e.Kind != ""
	}
	return false
}

func entryFieldValue(e EntryData, field string) string {
	switch field {
	case "role":
		return e.Role
	case "kind":
		return e.Kind
	case "timestamp":
		return e.Timestamp
	case "model":
		return e.Model
	case "text":
		return e.Text
	case "thinking":
		return e.Thinking
	case "toolName":
		return e.ToolName
	case "toolOutput":
		return e.ToolOutput
	case "adapter":
		return e.Adapter
	}
	return ""
}
