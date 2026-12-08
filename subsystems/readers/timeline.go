package readers

import (
	"fmt"
	"slices"

	"ofam.dev/o-json/subsystems/values"
)

// ReaderInput binds the source, configured profile, and live toggle values.
type ReaderInput struct {
	Root       values.Value
	Revision   values.Revision
	Definition Definition
	State      ReaderState
	EncodeJSON func(values.Value) ([]byte, error)
}

type Timeline struct {
	input   ReaderInput
	entries []Entry
}

func NewTimeline(input ReaderInput) Timeline { return Timeline{input: input} }

func (t Timeline) Project() (Timeline, error) {
	if t.input.EncodeJSON == nil {
		return Timeline{}, fmt.Errorf("reader projection requires the ordered JSON codec")
	}
	records, prefix, indexed := recordsAt(t.input.Root)
	if records == nil {
		return Timeline{}, nil
	}
	profile := NewProfile(t.input.Definition, t.input.EncodeJSON)
	var raw []EntryData
	for i, record := range records {
		path := prefix
		if indexed {
			path = path.Child(values.NewSegment(values.SegmentInput{Kind: values.SegmentIndex, Index: i}))
		}
		source := values.NewLocation(t.input.Revision.Ref(), t.input.Revision, path)
		raw = append(raw, profile.read(record, i, source)...)
	}
	correlateToolCalls(raw)
	return Timeline{entries: filterTimeline(raw, t.input.Definition, t.input.State)}, nil
}

func (t Timeline) Entries() []Entry { return slices.Clone(t.entries) }

func (t Timeline) Empty() bool { return len(t.entries) == 0 }

func recordsAt(root values.Value) ([]values.Value, values.Path, bool) {
	switch root.Kind() {
	case values.ArrayKind:
		return elements(root), values.Path{}, true
	case values.ObjectKind:
		path, _ := values.ParsePath("messages")
		if messages, ok := path.Lookup(root); ok && messages.Kind() == values.ArrayKind {
			return elements(messages), path, true
		}
		return []values.Value{root}, values.Path{}, false
	default:
		return nil, values.Path{}, false
	}
}

func correlateToolCalls(entries []EntryData) {
	toolNames := map[string]string{}
	for _, e := range entries {
		if e.Kind == "tool_call" && e.ToolCallID != "" && e.ToolName != "" {
			toolNames[e.ToolCallID] = e.ToolName
		}
	}
	for i, e := range entries {
		if e.Kind != "tool_result" || e.ToolName != "" {
			continue
		}
		name := toolNames[e.ToolCallID]
		if name == "" {
			name = e.ToolCallID
		}
		if name == "" {
			name = "tool"
		}
		entries[i].ToolName = name
	}
}
