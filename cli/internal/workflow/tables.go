package workflow

import (
	"github.com/delfimarime/hecate/cli/internal/kit/table"
	"github.com/delfimarime/hecate/plugin-sdk/notation"
)

// The columns of the sentence tables, as the language reference names them.
const (
	ColumnName      = "name"
	columnValue     = "value"
	columnArtifact  = "artifact"
	ColumnRunsAfter = "runs after"
	ColumnStage     = "stage"
	ColumnStart     = "start"
	ColumnStatus    = "status"
)

// The tables of the language: the columns each may have. An adapter reads a
// sentence's table with table.Read(t, JobsTable...).
var (
	// variablesTable is the `with the variables:` table of an action.
	variablesTable = []table.Column{{Name: ColumnName, Required: true}, {Name: columnValue}}
	// artifactsTable is the table of the `should have the artifacts:` expectations.
	artifactsTable = []table.Column{{Name: columnArtifact, Required: true}}
	// JobsTable is the table of the `the jobs should be:` expectations. Only name is
	// required, and an empty cell is not checked.
	JobsTable = []table.Column{
		{Name: ColumnName, Required: true},
		{Name: ColumnRunsAfter},
		{Name: ColumnStage},
		{Name: ColumnStart},
		{Name: ColumnStatus},
	}
)

// Variable is one row of a `with the variables:` table.
type Variable struct {
	Name, Value string
}

// ReadVariables reads a `with the variables:` table, in its order; nil when the
// sentence has none, the zero Table.
func ReadVariables(t notation.Table) ([]Variable, error) {
	if t.Header == nil && t.Rows == nil {
		return nil, nil
	}
	tbl, err := table.Read(t, variablesTable...)
	if err != nil {
		return nil, err //nolint:wrapcheck // the caller adds its provider's prefix
	}
	variables := make([]Variable, 0, len(tbl.Rows()))
	for _, r := range tbl.Rows() {
		variables = append(variables, Variable{Name: r.Value(ColumnName), Value: r.Value(columnValue)})
	}
	return variables, nil
}

// ReadArtifacts reads the artifacts of a `should have the artifacts:` table, in its
// order.
func ReadArtifacts(t notation.Table) ([]string, error) {
	tbl, err := table.Read(t, artifactsTable...)
	if err != nil {
		return nil, err //nolint:wrapcheck // the caller adds its provider's prefix
	}
	names := make([]string, 0, len(tbl.Rows()))
	for _, r := range tbl.Rows() {
		names = append(names, r.Value(columnArtifact))
	}
	return names, nil
}
