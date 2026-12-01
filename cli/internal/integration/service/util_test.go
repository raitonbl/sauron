package service

import "github.com/raitonbl/sauron/plugin-sdk/step"

// The first row is the header.
func gherkinTable(rows ...[]string) step.Table {
	return step.Table{Header: rows[0], Rows: rows[1:]}
}
