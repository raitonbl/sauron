package notation

import (
	"context"
	"fmt"
)

// Resolver fills the dynamic values of a text, such as {{ .Values.version }}.
type Resolver func(ctx context.Context, text string) (string, error)

// Values converts a step's captures, one text per placeholder, and its block, a Table or
// a DocString (ignored without one), to the declaration's values: each placeholder's
// value, then the block. A nil resolve leaves dynamic values as written; otherwise each
// value, table cell and doc string is filled with it first.
func (d Declaration) Values(ctx context.Context, captures []string, block any, resolve Resolver) ([]any, error) {
	var fill filler
	if resolve != nil {
		fill = func(text string) (string, error) { return resolve(ctx, text) }
	}
	out := make([]any, 0, len(captures)+1)
	for i, t := range d.Types {
		v, err := t.convertFilled(captures[i], fill)
		if err != nil {
			return nil, err
		}
		out = append(out, v)
	}
	switch d.Block {
	case TableBlock:
		table, _ := block.(Table)
		t, err := fillTable(table, fill)
		if err != nil {
			return nil, err
		}
		out = append(out, t)
	case DocStringBlock:
		doc, _ := block.(DocString)
		if fill != nil {
			content, err := fill(doc.Content)
			if err != nil {
				return nil, fmt.Errorf("{docstring}: %w", err)
			}
			doc.Content = content
		}
		out = append(out, doc)
	}
	return out, nil
}

func fillTable(t Table, fill filler) (Table, error) {
	if fill == nil {
		return t, nil
	}
	out := Table{Header: make([]string, len(t.Header)), Rows: make([][]string, len(t.Rows))}
	cell := func(row int, s string) (string, error) {
		v, err := fill(s)
		if err != nil {
			return "", fmt.Errorf("{table} row %d: %w", row+1, err)
		}
		return v, nil
	}
	var err error
	for j, c := range t.Header {
		if out.Header[j], err = cell(0, c); err != nil {
			return Table{}, err
		}
	}
	for i, row := range t.Rows {
		out.Rows[i] = make([]string, len(row))
		for j, c := range row {
			if out.Rows[i][j], err = cell(i+1, c); err != nil {
				return Table{}, err
			}
		}
	}
	return out, nil
}
