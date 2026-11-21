// Package table reads the tables of Gherkin sentences. The first row is the header:
// it says what each column holds, in any order. Every later row is read by column
// name, so a sentence never depends on where a column sits or on which optional
// columns a scenario wrote.
package table

import (
	"errors"
	"fmt"
	"slices"

	"github.com/cucumber/godog"
	messages "github.com/cucumber/messages/go/v34"
)

// ErrInvalid is returned for a table that is missing, has an unknown or repeated
// column, lacks a required column, has a row of the wrong width, or leaves a
// required cell empty.
var ErrInvalid = errors.New("table: invalid")

// Column is a column a sentence's table may have.
type Column struct {
	// Name is the header that identifies the column.
	Name string
	// Required means the column must be present and none of its cells empty.
	Required bool
}

// Table is a sentence table read by its header.
type Table struct {
	index map[string]int
	rows  []Row
}

// Row is one row of a table after the header.
type Row struct {
	table *Table
	cells []string
}

// Read reads t, whose first row is the header. Every header must name one of
// columns, at most once; every required column must be present and filled in.
func Read(t *godog.Table, columns ...Column) (*Table, error) {
	if t == nil || len(t.Rows) == 0 {
		return nil, fmt.Errorf("%w: a table is required", ErrInvalid)
	}
	out, err := readHeader(t.Rows[0], columns)
	if err != nil {
		return nil, err
	}
	for n, r := range t.Rows[1:] {
		row, err := out.readRow(r, columns)
		if err != nil {
			return nil, fmt.Errorf("%w: row %d: %w", ErrInvalid, n+1, err)
		}
		out.rows = append(out.rows, row)
	}
	return out, nil
}

// readHeader maps each column the header names to its position.
func readHeader(header *messages.PickleTableRow, columns []Column) (*Table, error) {
	out := &Table{index: make(map[string]int, len(header.Cells))}
	for i, c := range header.Cells {
		if !slices.ContainsFunc(columns, func(col Column) bool { return col.Name == c.Value }) {
			return nil, fmt.Errorf("%w: unknown column %q", ErrInvalid, c.Value)
		}
		if _, dup := out.index[c.Value]; dup {
			return nil, fmt.Errorf("%w: column %q appears twice", ErrInvalid, c.Value)
		}
		out.index[c.Value] = i
	}
	for _, col := range columns {
		if !out.Has(col.Name) && col.Required {
			return nil, fmt.Errorf("%w: the %q column is required", ErrInvalid, col.Name)
		}
	}
	return out, nil
}

// readRow reads a row after the header. Its error says what is wrong with the row.
func (t *Table) readRow(r *messages.PickleTableRow, columns []Column) (Row, error) {
	if len(r.Cells) != len(t.index) {
		return Row{}, fmt.Errorf("has %d cells, the header %d", len(r.Cells), len(t.index))
	}
	row := Row{table: t, cells: make([]string, len(r.Cells))}
	for i, c := range r.Cells {
		row.cells[i] = c.Value
	}
	for _, col := range columns {
		if col.Required && row.Value(col.Name) == "" {
			return Row{}, fmt.Errorf("has an empty %q cell", col.Name)
		}
	}
	return row, nil
}

// Has reports whether the header names column.
func (t *Table) Has(column string) bool {
	_, ok := t.index[column]
	return ok
}

// Rows returns the rows after the header, in order.
func (t *Table) Rows() []Row {
	return slices.Clone(t.rows)
}

// Value returns the cell of column in the row. It is empty when the cell is empty
// or the table has no such column: either way, the language does not check it.
func (r Row) Value(column string) string {
	i, ok := r.table.index[column]
	if !ok {
		return ""
	}
	return r.cells[i]
}
