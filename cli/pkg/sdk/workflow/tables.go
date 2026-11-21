package workflow

import "github.com/delfimarime/hecate/cli/pkg/sdk/kit/common/table"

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
