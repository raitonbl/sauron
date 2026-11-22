package expect

import (
	"errors"
	"fmt"
	"strings"

	"github.com/delfimarime/hecate/cli/internal/integration/provider"
)

// readsStart reports whether a row checks how a job starts.
func readsStart(rows []provider.JobRow) bool {
	for _, r := range rows {
		if r.Start != "" {
			return true
		}
	}
	return false
}

// readsStage reports whether a row checks a job's stage.
func readsStage(rows []provider.JobRow) bool {
	for _, r := range rows {
		if r.Stage != "" {
			return true
		}
	}
	return false
}

// checkJobRows checks every row, and, for an exact table, that no other job exists.
// A row that can no longer hold fails the table at once, with every such row named.
func checkJobRows(rows []provider.JobRow, jobs []Job, match matcher, exactly bool) (string, bool, error) {
	var pending []string
	var failed []error
	for _, r := range rows {
		p, err := checkJobRow(r, jobs, match)
		switch {
		case err != nil:
			failed = append(failed, fmt.Errorf("job %s: %w", r.Name, err))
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
func checkJobRow(r provider.JobRow, jobs []Job, match matcher) (string, error) {
	named := selectJobs(jobs, r.Name, match)
	if len(named) == 0 {
		return fmt.Sprintf("no job %q yet", r.Name), nil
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

func checkStage(r provider.JobRow, j Job) (string, error) {
	if r.Stage != "" && j.Stage != r.Stage {
		return "", fmt.Errorf("%w: %s is in stage %q, expected %q", ErrNotMet, j.Name, j.Stage, r.Stage)
	}
	return "", nil
}

func checkStart(r provider.JobRow, j Job) (string, error) {
	switch {
	case r.Start == "":
		return "", nil
	case j.Start == "":
		return fmt.Sprintf("the start of job %q is not known yet", j.Name), nil
	case j.Start != r.Start:
		return "", fmt.Errorf("%w: %s starts %s, expected %s", ErrNotMet, j.Name, j.Start, r.Start)
	default:
		return "", nil
	}
}

func checkStatus(r provider.JobRow, j Job) (string, error) {
	if r.Status == "" {
		return "", nil
	}
	got, err := j.state()
	if err != nil {
		return "", err
	}
	done, err := provider.Reached(got, r.Status)
	if err != nil || done {
		return "", err //nolint:wrapcheck // named by checkJobRows
	}
	return fmt.Sprintf("job %q is %s", j.Name, got), nil
}

// checkRunsAfter checks that j did not start before every job it runs after had
// completed, from the times the provider reports. A job that has not started holds
// once those jobs have completed. It proves the order of execution, not a declared
// dependency.
func checkRunsAfter(r provider.JobRow, j Job, jobs []Job, match matcher) (string, error) {
	for _, ref := range r.RunsAfter {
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
func unlistedJobs(rows []provider.JobRow, jobs []Job, match matcher) []error {
	var out []error
	for _, j := range jobs {
		listed := false
		for _, r := range rows {
			listed = listed || match(r.Name, j.Name)
		}
		if !listed {
			out = append(out, fmt.Errorf("%w: job %s is not in the table", ErrNotMet, j.Name))
		}
	}
	return out
}
