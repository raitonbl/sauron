package provider

import (
	"fmt"
	"strings"

	"github.com/delfimarime/hecate/plugin-sdk/step"
)

// The columns of the sentence tables, as the language reference names them.
const (
	columnName      = "name"
	columnValue     = "value"
	columnArtifact  = "artifact"
	columnRunsAfter = "runs after"
	columnStage     = "stage"
	columnStart     = "start"
	columnStatus    = "status"
)

// The tables of the language: the columns each may have.
var (
	// variablesTable is the `with the variables:` table of an action.
	variablesTable = []step.Column{{Name: columnName, Required: true}, {Name: columnValue}}
	// artifactsTable is the table of the `should have the artifacts:` expectations.
	artifactsTable = []step.Column{{Name: columnArtifact, Required: true}}
	// jobsTable is the table of the `the jobs should be:` expectations. Only name is
	// required.
	jobsTable = []step.Column{
		{Name: columnName, Required: true},
		{Name: columnRunsAfter},
		{Name: columnStage},
		{Name: columnStart},
		{Name: columnStatus},
	}
)

// Variable is one row of a `with the variables:` table.
type Variable struct {
	Name, Value string
}

// JobRow is one row of a `the jobs should be:` table. An empty cell is the zero value
// and is not checked.
type JobRow struct {
	Name      string
	RunsAfter []string
	Stage     string
	Start     StartMode
	Status    Status
}

// ReadVariables reads a `with the variables:` table, in its order.
func ReadVariables(t step.Table) ([]Variable, error) {
	rows, err := t.Read(variablesTable...)
	if err != nil {
		return nil, err //nolint:wrapcheck // the binder names the table
	}
	variables := make([]Variable, 0, len(rows))
	for _, r := range rows {
		variables = append(variables, Variable{Name: r.Value(columnName), Value: r.Value(columnValue)})
	}
	return variables, nil
}

// ReadArtifacts reads the artifacts of a `should have the artifacts:` table, in its
// order.
func ReadArtifacts(t step.Table) ([]string, error) {
	rows, err := t.Read(artifactsTable...)
	if err != nil {
		return nil, err //nolint:wrapcheck // the binder names the table
	}
	names := make([]string, 0, len(rows))
	for _, r := range rows {
		names = append(names, r.Value(columnArtifact))
	}
	return names, nil
}

// ReadJobRows reads a `the jobs should be:` table, in its order, and checks each start
// mode and status.
func ReadJobRows(t step.Table) ([]JobRow, error) {
	cells, err := t.Read(jobsTable...)
	if err != nil {
		return nil, err //nolint:wrapcheck // the binder names the table
	}
	rows := make([]JobRow, 0, len(cells))
	for _, c := range cells {
		r, err := readJobRow(c)
		if err != nil {
			return nil, fmt.Errorf("%w: job %s: %w", step.ErrTable, c.Value(columnName), err)
		}
		rows = append(rows, r)
	}
	return rows, nil
}

func readJobRow(c step.Row) (JobRow, error) {
	r := JobRow{Name: c.Value(columnName), Stage: c.Value(columnStage)}
	for dep := range strings.SplitSeq(c.Value(columnRunsAfter), ",") {
		if dep = strings.TrimSpace(dep); dep != "" {
			r.RunsAfter = append(r.RunsAfter, dep)
		}
	}
	var err error
	if s := c.Value(columnStart); s != "" {
		if r.Start, err = ParseStartMode(s); err != nil {
			return r, err
		}
	}
	if s := c.Value(columnStatus); s != "" {
		r.Status, err = ParseStatus(s)
	}
	return r, err
}
