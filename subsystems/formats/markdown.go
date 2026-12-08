package formats

import (
	"fmt"
	"io"
	"strings"
)

// ExportMarkdownTable writes the logical table using GFM table syntax.
func ExportMarkdownTable(w io.Writer, table Table) error {
	columns := table.Columns()
	if len(columns) == 0 {
		return nil
	}
	separator := make([]string, len(columns))
	for i := range separator {
		separator[i] = "---"
	}
	if err := writeMarkdownRow(w, columns); err != nil {
		return err
	}
	if err := writeMarkdownRow(w, separator); err != nil {
		return err
	}
	return table.writeRows(func(row []string) error { return writeMarkdownRow(w, row) })
}

var markdownCellEscapes = strings.NewReplacer("|", `\|`, "\r\n", "<br>", "\n", "<br>", "\r", "<br>")

func writeMarkdownRow(w io.Writer, row []string) error {
	cells := make([]string, len(row))
	for i, cell := range row {
		cells[i] = markdownCellEscapes.Replace(cell)
	}
	_, err := fmt.Fprintf(w, "| %s |\n", strings.Join(cells, " | "))
	return err
}
