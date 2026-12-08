package documents

import (
	"fmt"
	"strings"
)

type EmbeddedEdit struct {
	Expected string
	Value    any
}

// Splice validates the indexed source and replaces each top-level span.
func (e Extraction) Splice(edit EmbeddedEdit) (string, error) {
	set, err := e.Scan()
	if err != nil {
		return "", err
	}
	return set.splice(edit)
}

func (d DocumentSet) splice(edit EmbeddedEdit) (string, error) {
	if edit.Expected != d.source {
		return "", fmt.Errorf("the source changed after its document spans were indexed")
	}
	tops := topLevel(d.records())
	values, err := spliceValues(edit.Value, len(tops))
	if err != nil {
		return "", err
	}
	return spliceSpans(d.source, tops, values)
}

func topLevel(records []RecordInput) []RecordInput {
	var tops []RecordInput
	for _, record := range records {
		if record.Parent < 0 {
			tops = append(tops, record)
		}
	}
	return tops
}

func spliceValues(value any, count int) ([]any, error) {
	if count == 1 {
		return []any{value}, nil
	}
	items := arrayItems(value)
	if len(items) != count || count == 0 {
		return nil, fmt.Errorf("splice needs one value per document (%d); the pipeline changed their number: save as a new file with W", count)
	}
	return items, nil
}

func spliceSpans(raw string, records []RecordInput, values []any) (string, error) {
	var out strings.Builder
	start := 0
	for i, record := range records {
		if record.Start < start || record.End > len(raw) || record.Start >= record.End {
			return "", fmt.Errorf("document %d: its span is out of the text", record.Index+1)
		}
		span := raw[record.Start:record.End]
		data, err := encodeValue(values[i], "json", strings.Contains(span, "\n"))
		if err != nil {
			return "", err
		}
		out.WriteString(raw[start:record.Start])
		out.Write(data)
		start = record.End
	}
	out.WriteString(raw[start:])
	return out.String(), nil
}
