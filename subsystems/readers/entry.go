package readers

import "ofam.dev/o-json/subsystems/values"

// EntryData is the field mapping produced by a profile, with its exact source.
type EntryData struct {
	SourceIndex                                      int
	Source                                           values.Location
	Adapter, Role, Kind, Timestamp, Model            string
	Text, Thinking, ToolCallID, ToolName, ToolOutput string
	ToolInput                                        values.Value
}

// Entry retains each projection and its source location.
type Entry struct {
	data EntryData
}

func newEntry(data EntryData) Entry     { return Entry{data: data} }
func (e Entry) Data() EntryData         { return e.data }
func (e Entry) Source() values.Location { return e.data.Source }
