package formats

import (
	"encoding/csv"
	"fmt"
	"io"
	"strings"
)

// ParseDelimited parses CSV or TSV input with a header row into []any of ordered Objects.
func ParseDelimited(raw string, comma rune) ([]any, error) {
	if strings.TrimSpace(raw) == "" {
		return nil, ErrEmpty
	}
	r := csv.NewReader(strings.NewReader(raw))
	r.Comma = comma
	r.FieldsPerRecord = -1
	r.LazyQuotes = true
	recs, err := r.ReadAll()
	if err != nil {
		return nil, err
	}
	if len(recs) == 0 {
		return nil, ErrEmpty
	}
	headers := recs[0]
	for i, h := range headers {
		h = strings.TrimPrefix(h, "\ufeff") // strip UTF-8 BOM on first header
		if h == "" {
			h = fmt.Sprintf("col%d", i+1)
		}
		headers[i] = h
	}
	out := make([]any, 0, max(len(recs)-1, 0))
	for _, rec := range recs[1:] {
		row := make(Object, 0, len(headers))
		for i, h := range headers {
			val := ""
			if i < len(rec) {
				val = rec[i]
			}
			row = append(row, NewField(h, val))
		}
		for i := len(headers); i < len(rec); i++ {
			row = append(row, NewField(fmt.Sprintf("col%d", i+1), rec[i]))
		}
		out = append(out, row)
	}
	return out, nil
}

// ExportDelimited writes every column and cell in the logical table.
func ExportDelimited(w io.Writer, table Table, comma rune) error {
	writer := csv.NewWriter(w)
	writer.Comma = comma
	if err := writer.Write(table.Columns()); err != nil {
		return err
	}
	if err := table.writeRows(writer.Write); err != nil {
		return err
	}
	writer.Flush()
	return writer.Error()
}
