package workflow

import (
	"github.com/cucumber/godog"

	"github.com/delfimarime/hecate/cli/pkg/sdk/kit/common/table"
)

// The columns of the sentence tables, as the language reference names them.
const (
	ColumnName      = "name"
	ColumnValue     = "value"
	ColumnArtifact  = "artifact"
	ColumnRunsAfter = "runs after"
	ColumnStage     = "stage"
	ColumnStart     = "start"
	ColumnStatus    = "status"
)

// The tables of the language: the columns each may have. An adapter reads a
// sentence's table with table.Read(t, JobsTable...).
var (
	// ParametersTable is the `with parameters:` table of an action.
	ParametersTable = []table.Column{{Name: ColumnName, Required: true}, {Name: ColumnValue}}
	// ArtifactsTable is the table of the `should have the artifacts:` expectations.
	ArtifactsTable = []table.Column{{Name: ColumnArtifact, Required: true}}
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

// Parameter is one row of a `with parameters:` table.
type Parameter struct {
	Name, Value string
}

// ReadParameters reads a `with parameters:` table, in its order; nil when the
// sentence has none.
func ReadParameters(t *godog.Table) ([]Parameter, error) {
	if t == nil {
		return nil, nil
	}
	tbl, err := table.Read(t, ParametersTable...)
	if err != nil {
		return nil, err //nolint:wrapcheck // the caller adds its provider's prefix
	}
	params := make([]Parameter, 0, len(tbl.Rows()))
	for _, r := range tbl.Rows() {
		params = append(params, Parameter{Name: r.Value(ColumnName), Value: r.Value(ColumnValue)})
	}
	return params, nil
}

// ReadArtifacts reads the artifacts of a `should have the artifacts:` table, in its
// order.
func ReadArtifacts(t *godog.Table) ([]string, error) {
	tbl, err := table.Read(t, ArtifactsTable...)
	if err != nil {
		return nil, err //nolint:wrapcheck // the caller adds its provider's prefix
	}
	names := make([]string, 0, len(tbl.Rows()))
	for _, r := range tbl.Rows() {
		names = append(names, r.Value(ColumnArtifact))
	}
	return names, nil
}
