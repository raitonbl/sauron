package service

import (
	"fmt"
	"regexp"
	"strings"

	"github.com/delfimarime/sauron/plugin-sdk/step"
)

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

var (
	VariablesTable = []step.Column{{Name: columnName, Required: true}, {Name: columnValue}}
	ArtifactsTable = []step.Column{{Name: columnArtifact, Required: true}}
	JobsTable      = []step.Column{
		{Name: columnName, Required: true},
		{Name: columnRunsAfter},
		{Name: columnStage},
		{Name: columnStart},
		{Name: columnStatus},
	}
	EntriesTable = []step.Column{{Name: columnEntry, Required: true}, {Name: columnSize}, {Name: columnSHA256}}
	HeadersTable = []step.Column{{Name: columnHeader, Required: true}, {Name: columnValue}}
	LabelsTable  = []step.Column{{Name: columnLabel, Required: true}, {Name: columnValue}}
)

var sha256Text = regexp.MustCompile(`^[0-9a-f]{64}$`)

type Variable struct {
	Name, Value string
}

// An empty cell of a JobRow is the zero value and is not checked.
type JobRow struct {
	Name      string
	RunsAfter []string
	Stage     string
	Start     StartMode
	Status    Status
}

// A nil Size and an empty SHA256 are not checked.
type Entry struct {
	Glob   step.Glob
	Size   *step.Size
	SHA256 string
}

// readRows reads t as columns and builds a T from each row; a row that fails is named by
// its first column, as what.
func readRows[T any](t step.Table, columns []step.Column, what string, build func(step.Row) (T, error)) ([]T, error) {
	rows, err := t.Read(columns...)
	if err != nil {
		return nil, err
	}
	out := make([]T, 0, len(rows))
	for _, r := range rows {
		v, err := build(r)
		if err != nil {
			return nil, fmt.Errorf("%w: %s %s: %w", step.ErrTable, what, r.Value(columns[0].Name), err)
		}
		out = append(out, v)
	}
	return out, nil
}

func ReadVariables(t step.Table) ([]Variable, error) {
	return readRows(t, VariablesTable, "variable", func(r step.Row) (Variable, error) {
		return Variable{Name: r.Value(columnName), Value: r.Value(columnValue)}, nil
	})
}

func ReadArtifacts(t step.Table) ([]string, error) {
	return readRows(t, ArtifactsTable, "artifact", func(r step.Row) (string, error) {
		return r.Value(columnArtifact), nil
	})
}

func ReadJobRows(t step.Table) ([]JobRow, error) {
	return readRows(t, JobsTable, "job", readJobRow)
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
		if r.Start, err = parseStartMode(s); err != nil {
			return r, err
		}
	}
	if s := c.Value(columnStatus); s != "" {
		r.Status, err = ParseStatus(s)
	}
	return r, err
}

func ReadHeaders(t step.Table) ([]Header, error) {
	return readRows(t, HeadersTable, "header", func(r step.Row) (Header, error) {
		return Header{Name: r.Value(columnHeader), Value: r.Value(columnValue)}, nil
	})
}

func ReadLabels(t step.Table) ([]Label, error) {
	return readRows(t, LabelsTable, "label", func(r step.Row) (Label, error) {
		return Label{Name: r.Value(columnLabel), Value: r.Value(columnValue)}, nil
	})
}

// ReadEntries lowercases each SHA-256.
func ReadEntries(t step.Table) ([]Entry, error) {
	return readRows(t, EntriesTable, "entry", readEntry)
}

func readEntry(c step.Row) (Entry, error) {
	var e Entry
	var err error
	if e.Glob, err = step.ParseGlob(c.Value(columnEntry)); err != nil {
		return e, err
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
