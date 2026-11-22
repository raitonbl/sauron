package expect

import (
	"errors"
	"fmt"
	"strings"

	"github.com/delfimarime/hecate/cli/internal/kit/table"
	"github.com/delfimarime/hecate/cli/internal/workflow"
	"github.com/delfimarime/hecate/plugin-sdk/notation"
)

// jobRow is one row of a jobs table. An empty cell is not checked.
type jobRow struct {
	name      string
	runsAfter []string
	stage     string
	start     workflow.StartMode
	status    workflow.Status
}

// readJobRows reads and validates a jobs table, by its header.
func readJobRows(t notation.Table) ([]jobRow, error) {
	tbl, err := table.Read(t, workflow.JobsTable...)
	if err != nil {
		return nil, err //nolint:wrapcheck // the caller adds its provider's prefix
	}
	rows := make([]jobRow, 0, len(tbl.Rows()))
	for _, c := range tbl.Rows() {
		r, err := readJobRow(c)
		if err != nil {
			return nil, fmt.Errorf("%w: job %s: %w", table.ErrInvalid, c.Value(workflow.ColumnName), err)
		}
		rows = append(rows, r)
	}
	return rows, nil
}

// readJobRow reads one row of a jobs table.
func readJobRow(c table.Row) (jobRow, error) {
	r := jobRow{name: c.Value(workflow.ColumnName), stage: c.Value(workflow.ColumnStage)}
	for dep := range strings.SplitSeq(c.Value(workflow.ColumnRunsAfter), ",") {
		if dep = strings.TrimSpace(dep); dep != "" {
			r.runsAfter = append(r.runsAfter, dep)
		}
	}
	var err error
	if s := c.Value(workflow.ColumnStart); s != "" {
		if r.start, err = workflow.ParseStartMode(s); err != nil {
			return r, err //nolint:wrapcheck // wrapped by readJobRows
		}
	}
	if s := c.Value(workflow.ColumnStatus); s != "" {
		r.status, err = workflow.ParseStatus(s)
	}
	return r, err //nolint:wrapcheck // wrapped by readJobRows
}

// readsStart reports whether a row checks how a job starts.
func readsStart(rows []jobRow) bool {
	for _, r := range rows {
		if r.start != "" {
			return true
		}
	}
	return false
}

// readsStage reports whether a row checks a job's stage.
func readsStage(rows []jobRow) bool {
	for _, r := range rows {
		if r.stage != "" {
			return true
		}
	}
	return false
}

// checkJobRows checks every row, and, for an exact table, that no other job exists.
// A row that can no longer hold fails the table at once, with every such row named.
func checkJobRows(rows []jobRow, jobs []Job, match matcher, exactly bool) (string, bool, error) {
	var pending []string
	var failed []error
	for _, r := range rows {
		p, err := checkJobRow(r, jobs, match)
		switch {
		case err != nil:
			failed = append(failed, fmt.Errorf("job %s: %w", r.name, err))
		case p != "":
			pending = append(pending, p)
		}
	}
	if exactly {
		failed = append(failed, unlistedJobs(rows, jobs, match)...)
	}
	if len(failed) > 0 {
		return "", false, errors.Join(failed...)
	}
	return strings.Join(pending, "; "), len(pending) == 0, nil
}

// checkJobRow checks one row against every job its reference names. It returns what
// it still waits for, or "" once the row holds.
func checkJobRow(r jobRow, jobs []Job, match matcher) (string, error) {
	named := selectJobs(jobs, r.name, match)
	if len(named) == 0 {
		return fmt.Sprintf("no job %q yet", r.name), nil
	}
	for _, j := range named {
		checks := []func() (string, error){
			func() (string, error) { return checkStage(r, j) },
			func() (string, error) { return checkStart(r, j) },
			func() (string, error) { return checkStatus(r, j) },
			func() (string, error) { return checkRunsAfter(r, j, jobs, match) },
		}
		for _, c := range checks {
			if p, err := c(); err != nil || p != "" {
				return p, err
			}
		}
	}
	return "", nil
}

func checkStage(r jobRow, j Job) (string, error) {
	if r.stage != "" && j.Stage != r.stage {
		return "", fmt.Errorf("%w: %s is in stage %q, expected %q", ErrNotMet, j.Name, j.Stage, r.stage)
	}
	return "", nil
}

func checkStart(r jobRow, j Job) (string, error) {
	switch {
	case r.start == "":
		return "", nil
	case j.Start == "":
		return fmt.Sprintf("the start of job %q is not known yet", j.Name), nil
	case j.Start != r.start:
		return "", fmt.Errorf("%w: %s starts %s, expected %s", ErrNotMet, j.Name, j.Start, r.start)
	default:
		return "", nil
	}
}

func checkStatus(r jobRow, j Job) (string, error) {
	if r.status == "" {
		return "", nil
	}
	got, err := j.state()
	if err != nil {
		return "", err
	}
	done, err := workflow.Reached(got, r.status)
	if err != nil || done {
		return "", err //nolint:wrapcheck // named by checkJobRows
	}
	return fmt.Sprintf("job %q is %s", j.Name, got), nil
}

// checkRunsAfter checks that j did not start before every job it runs after had
// completed, from the times the provider reports. A job that has not started holds
// once those jobs have completed. It proves the order of execution, not a declared
// dependency.
func checkRunsAfter(r jobRow, j Job, jobs []Job, match matcher) (string, error) {
	for _, ref := range r.runsAfter {
		deps := selectJobs(jobs, ref, match)
		if len(deps) == 0 {
			return fmt.Sprintf("no job %q yet", ref), nil
		}
		for _, d := range deps {
			st, err := d.state()
			if err != nil {
				return "", err
			}
			switch {
			case j.StartedAt == nil && !st.IsFinal():
				return fmt.Sprintf("job %q is %s", d.Name, st), nil
			case j.StartedAt == nil:
				continue
			case !st.IsFinal() || (d.FinishedAt != nil && d.FinishedAt.After(*j.StartedAt)):
				return "", fmt.Errorf("%w: %s started before %s completed", ErrNotMet, j.Name, d.Name)
			}
		}
	}
	return "", nil
}

// unlistedJobs names the jobs no row refers to.
func unlistedJobs(rows []jobRow, jobs []Job, match matcher) []error {
	var out []error
	for _, j := range jobs {
		listed := false
		for _, r := range rows {
			listed = listed || match(r.name, j.Name)
		}
		if !listed {
			out = append(out, fmt.Errorf("%w: job %s is not in the table", ErrNotMet, j.Name))
		}
	}
	return out
}
