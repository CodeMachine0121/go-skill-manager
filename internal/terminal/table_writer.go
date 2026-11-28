package terminal

import (
	"fmt"
	"io"
	"strings"
	"text/tabwriter"
)

// TableWriter lays out rows in aligned columns.
type TableWriter struct {
	writer *tabwriter.Writer
}

// NewTableWriter writes the table to out.
func NewTableWriter(out io.Writer) *TableWriter {
	return &TableWriter{writer: tabwriter.NewWriter(out, 0, 0, 2, ' ', 0)}
}

// Row adds one row.
func (table *TableWriter) Row(cells ...string) {
	fmt.Fprintln(table.writer, strings.Join(cells, "\t"))
}

// Flush writes the table out.
func (table *TableWriter) Flush() error {
	if err := table.writer.Flush(); err != nil {
		return fmt.Errorf("write table: %w", err)
	}
	return nil
}
