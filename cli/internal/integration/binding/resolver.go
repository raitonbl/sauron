package binding

import (
	"context"
	"fmt"

	"github.com/delfimarime/hecate/plugin-sdk/step"
)

// Resolver fills the dynamic values of a text, such as {{ .Values.version }}.
type Resolver func(ctx context.Context, text string) (string, error)

// filler fills the dynamic values of a text.
type filler func(string) (string, error)

func fillTable(t step.Table, fill filler) (step.Table, error) {
	if fill == nil {
		return t, nil
	}
	out := step.Table{Header: make([]string, len(t.Header)), Rows: make([][]string, len(t.Rows))}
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
			return step.Table{}, err
		}
	}
	for i, row := range t.Rows {
		out.Rows[i] = make([]string, len(row))
		for j, c := range row {
			if out.Rows[i][j], err = cell(i+1, c); err != nil {
				return step.Table{}, err
			}
		}
	}
	return out, nil
}

func fillDocString(doc step.DocString, fill filler) (step.DocString, error) {
	if fill == nil {
		return doc, nil
	}
	content, err := fill(doc.Content)
	if err != nil {
		return step.DocString{}, fmt.Errorf("{docstring}: %w", err)
	}
	doc.Content = content
	return doc, nil
}
