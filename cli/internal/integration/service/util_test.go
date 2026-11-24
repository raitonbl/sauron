package service

import "github.com/delfimarime/sauron/plugin-sdk/step"

// gherkinTable builds a sentence table from its rows, the header first.
func gherkinTable(rows ...[]string) step.Table {
	return step.Table{Header: rows[0], Rows: rows[1:]}
}
