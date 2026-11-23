package service

import (
	"fmt"
	"regexp"
	"strings"

	"github.com/delfimarime/sauron/plugin-sdk/step"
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
	columnEntry     = "entry"
	columnSize      = "size"
	columnSHA256    = "sha256"
	columnHeader    = "header"
	columnLabel     = "label"
)

// The tables of the language: the columns each may have.
var (
	// VariablesTable is the `with the variables:` table of an action.
	VariablesTable = []step.Column{{Name: columnName, Required: true}, {Name: columnValue}}
	// ArtifactsTable is the table of the `should have the artifacts:` expectations.
	ArtifactsTable = []step.Column{{Name: columnArtifact, Required: true}}
	// JobsTable is the table of the `the jobs should be:` expectations. Only name is
	// required.
	JobsTable = []step.Column{
		{Name: columnName, Required: true},
		{Name: columnRunsAfter},
		{Name: columnStage},
		{Name: columnStart},
		{Name: columnStatus},
	}
	// EntriesTable is the table of the archive and artifact `should contain` checks.
	EntriesTable = []step.Column{{Name: columnEntry, Required: true}, {Name: columnSize}, {Name: columnSHA256}}
	// HeadersTable is the `with the headers` table of a download.
	HeadersTable = []step.Column{{Name: columnHeader, Required: true}, {Name: columnValue}}
	// LabelsTable is the table of an image's `should have the labels` check.
	LabelsTable = []step.Column{{Name: columnLabel, Required: true}, {Name: columnValue}}
)

var sha256Text = regexp.MustCompile(`^[0-9a-f]{64}$`)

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

// Entry is one row of an entries table: a glob matched against the file entries of an
// archive, and the size and SHA-256 its matches must have. nil Size and empty SHA256
// are not checked.
type Entry struct {
	Glob   step.Glob
	Size   *step.Size
	SHA256 string
}

// ReadVariables reads a `with the variables:` table, in its order.
func ReadVariables(t step.Table) ([]Variable, error) {
	rows, err := t.Read(VariablesTable...)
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
	rows, err := t.Read(ArtifactsTable...)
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
	cells, err := t.Read(JobsTable...)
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

// ReadHeaders reads a `with the headers` table, in its order.
func ReadHeaders(t step.Table) ([]Header, error) {
	rows, err := t.Read(HeadersTable...)
	if err != nil {
		return nil, err //nolint:wrapcheck // the binder names the table
	}
	headers := make([]Header, 0, len(rows))
	for _, r := range rows {
		headers = append(headers, Header{Name: r.Value(columnHeader), Value: r.Value(columnValue)})
	}
	return headers, nil
}

// ReadLabels reads a labels table, in its order.
func ReadLabels(t step.Table) ([]Label, error) {
	rows, err := t.Read(LabelsTable...)
	if err != nil {
		return nil, err //nolint:wrapcheck // the binder names the table
	}
	labels := make([]Label, 0, len(rows))
	for _, r := range rows {
		labels = append(labels, Label{Name: r.Value(columnLabel), Value: r.Value(columnValue)})
	}
	return labels, nil
}

// ReadEntries reads an entries table, in its order, and checks each glob, size and
// SHA-256, which it lowercases.
func ReadEntries(t step.Table) ([]Entry, error) {
	cells, err := t.Read(EntriesTable...)
	if err != nil {
		return nil, err //nolint:wrapcheck // the binder names the table
	}
	entries := make([]Entry, 0, len(cells))
	for _, c := range cells {
		e, err := readEntry(c)
		if err != nil {
			return nil, fmt.Errorf("%w: entry %s: %w", step.ErrTable, c.Value(columnEntry), err)
		}
		entries = append(entries, e)
	}
	return entries, nil
}

func readEntry(c step.Row) (Entry, error) {
	var e Entry
	var err error
	if e.Glob, err = step.ParseGlob(c.Value(columnEntry)); err != nil {
		return e, err //nolint:wrapcheck // ReadEntries names the entry
	}
	if s := c.Value(columnSize); s != "" {
		size, err := step.ParseSize(s)
		if err != nil {
			return e, fmt.Errorf("size: %w", err)
		}
		e.Size = &size
	}
	if s := c.Value(columnSHA256); s != "" {
		if e.SHA256 = strings.ToLower(s); !sha256Text.MatchString(e.SHA256) {
			return e, fmt.Errorf("sha256 %q: not 64 hex digits", s)
		}
	}
	return e, nil
}
