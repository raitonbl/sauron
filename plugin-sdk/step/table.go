package step

import (
	"errors"
	"fmt"
	"slices"
)

// ErrTable is returned for a table that is missing, has an unknown or repeated
// column, lacks a required column, has a row of the wrong width, or leaves a
// required cell empty.
var ErrTable = errors.New("step: invalid table")

// Column is a column a sentence's table may have.
type Column struct {
	// Name is the header that identifies the column.
	Name string
	// Required means the column must be present and none of its cells empty.
	Required bool
}

// Row is one row of a table after the header, read by column name.
type Row struct {
	index map[string]int
	cells []string
}

// Read reads t by its header, which says what each column holds, in any order. Every
// header must name one of columns, at most once; every required column must be present
// and filled in. A sentence never depends on where a column sits or on which optional
// columns a scenario wrote.
func (t Table) Read(columns ...Column) ([]Row, error) {
	if len(t.Header) == 0 {
		return nil, fmt.Errorf("%w: a table is required", ErrTable)
	}
	index, err := readHeader(t.Header, columns)
	if err != nil {
		return nil, err
	}
	rows := make([]Row, 0, len(t.Rows))
	for n, cells := range t.Rows {
		row, err := readRow(index, cells, columns)
		if err != nil {
			return nil, fmt.Errorf("%w: row %d: %w", ErrTable, n+1, err)
		}
		rows = append(rows, row)
	}
	return rows, nil
}

// readHeader maps each column the header names to its position.
func readHeader(header []string, columns []Column) (map[string]int, error) {
	index := make(map[string]int, len(header))
	for i, c := range header {
		if !slices.ContainsFunc(columns, func(col Column) bool { return col.Name == c }) {
			return nil, fmt.Errorf("%w: unknown column %q", ErrTable, c)
		}
		if _, dup := index[c]; dup {
			return nil, fmt.Errorf("%w: column %q appears twice", ErrTable, c)
		}
		index[c] = i
	}
	for _, col := range columns {
		if _, ok := index[col.Name]; !ok && col.Required {
			return nil, fmt.Errorf("%w: the %q column is required", ErrTable, col.Name)
		}
	}
	return index, nil
}

// readRow reads a row after the header. Its error says what is wrong with the row.
func readRow(index map[string]int, cells []string, columns []Column) (Row, error) {
	if len(cells) != len(index) {
		return Row{}, fmt.Errorf("has %d cells, the header %d", len(cells), len(index))
	}
	row := Row{index: index, cells: slices.Clone(cells)}
	for _, col := range columns {
		if col.Required && row.Value(col.Name) == "" {
			return Row{}, fmt.Errorf("has an empty %q cell", col.Name)
		}
	}
	return row, nil
}

// Value returns the cell of column in the row. It is empty when the cell is empty
// or the table has no such column: either way, the language does not check it.
func (r Row) Value(column string) string {
	i, ok := r.index[column]
	if !ok {
		return ""
	}
	return r.cells[i]
}
