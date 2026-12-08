package readers

import "ofam.dev/o-json/subsystems/values"

// Canonical recognizes records already in the timeline export shape.
func Canonical(root values.Value, encode func(values.Value) ([]byte, error)) (Timeline, bool) {
	if encode == nil || root.Kind() != values.ArrayKind || root.Children().Empty() {
		return Timeline{}, false
	}
	var entries []Entry
	for i, elem := range elements(root) {
		role, hasRole := lookupKey(elem, "role")
		kind, hasKind := lookupKey(elem, "kind")
		if !hasRole || !hasKind {
			return Timeline{}, false
		}
		text := func(name string) string { return extractTextValue(encode, key(elem, name)) }
		entries = append(entries, newEntry(EntryData{
			SourceIndex: i, Role: extractTextValue(encode, role), Kind: extractTextValue(encode, kind),
			Timestamp: text("timestamp"), Model: text("model"), Text: text("text"),
			Thinking: text("thinking"), ToolName: text("toolName"), ToolOutput: text("toolOutput"),
			ToolInput: key(elem, "toolInput"),
		}))
	}
	return Timeline{entries: entries}, true
}
