package documents

import (
	"ofam.dev/o-json/subsystems/values"
)

// Record is a detached document in an extraction's coordinate space.
type Record struct {
	input RecordInput
}

func (r Record) Data() RecordInput {
	input := r.input
	input.Value = cloneDocValue(input.Value)
	return input
}

func (r Record) Value() values.Value { return toDocValue(r.input.Value) }

// DocumentSet indexes the decoded value against its original coordinate space.
type DocumentSet struct {
	native    any
	value     values.Value
	jsonl     bool
	extracted bool
	docs      []RecordInput
	source    string
}

func (d DocumentSet) indexed(source string) DocumentSet {
	d.source = source
	d.value = toDocValue(d.native)
	return d
}

func (d DocumentSet) NativeValue() any       { return cloneDocValue(d.native) }
func (d DocumentSet) Value() values.Value    { return d.value }
func (d DocumentSet) JSONL() bool            { return d.jsonl }
func (d DocumentSet) Extracted() bool        { return d.extracted }
func (d DocumentSet) records() []RecordInput { return d.docs }

func (d DocumentSet) Records() []Record {
	if d.docs == nil {
		return nil
	}
	records := make([]Record, len(d.docs))
	for i, record := range d.docs {
		records[i] = Record{input: record}
	}
	return records
}
