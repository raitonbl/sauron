package expect

import (
	"errors"
	"fmt"
	"strings"

	"github.com/raitonbl/sauron/plugin-sdk/pkg/watch"
	"github.com/raitonbl/sauron/plugin-sdk/step"

	"github.com/raitonbl/sauron/cli/internal/execution/integration/service"
)

func (x Expectations[ID]) readsStart(rows []service.JobRow) bool {
	for _, r := range rows {
		if r.Start != "" {
			return true
		}
	}
	return false
}

func (x Expectations[ID]) readsStage(rows []service.JobRow) bool {
	for _, r := range rows {
		if r.Stage != "" {
			return true
		}
	}
	return false
}

// A row that can no longer hold fails the table at once, with every such row named.
func (x Expectations[ID]) checkJobRows(rows []service.JobRow, jobs []Job, match jobRefMatcher, exactly bool) error {
	var pending []string
	var failed []error
	for _, r := range rows {
		p, err := x.checkJobRow(r, jobs, match)
		switch {
		case err != nil:
			failed = append(failed, fmt.Errorf("job %s: %w", r.Name, err))
		case p != "":
			pending = append(pending, p)
		}
	}
	if exactly {
		failed = append(failed, x.unlistedJobs(rows, jobs, match)...)
	}
	if len(failed) > 0 {
		return errors.Join(failed...)
	}
	if len(pending) > 0 {
		return watch.NotYet(strings.Join(pending, "; "))
	}
	return nil
}

// It returns what the row still waits for, or "" once it holds.
func (x Expectations[ID]) checkJobRow(r service.JobRow, jobs []Job, match jobRefMatcher) (string, error) {
	named := x.selectJobs(jobs, r.Name, match)
	if len(named) == 0 {
		return fmt.Sprintf("no job %q yet", r.Name), nil
	}
	for _, j := range named {
		checks := []func() (string, error){
			func() (string, error) { return x.checkStage(r, j) },
			func() (string, error) { return x.checkStart(r, j) },
			func() (string, error) { return x.checkStatus(r, j) },
			func() (string, error) { return x.checkRunsAfter(r, j, jobs, match) },
		}
		for _, c := range checks {
			if p, err := c(); err != nil || p != "" {
				return p, err
			}
		}
	}
	return "", nil
}

func (x Expectations[ID]) checkStage(r service.JobRow, j Job) (string, error) {
	if r.Stage != "" && j.Stage != r.Stage {
		return "", &step.MismatchError{Expected: fmt.Sprintf("stage %q", r.Stage), Actual: fmt.Sprintf("stage %q", j.Stage), Err: fmt.Errorf("%w: %s is in stage %q, expected %q", ErrNotMet, j.Name, j.Stage, r.Stage)}
	}
	return "", nil
}

func (x Expectations[ID]) checkStart(r service.JobRow, j Job) (string, error) {
	switch {
	case r.Start == "":
		return "", nil
	case j.Start == "":
		return fmt.Sprintf("the start of job %q is not known yet", j.Name), nil
	case j.Start != r.Start:
		return "", &step.MismatchError{Expected: string(r.Start), Actual: string(j.Start), Err: fmt.Errorf("%w: %s starts %s, expected %s", ErrNotMet, j.Name, j.Start, r.Start)}
	default:
		return "", nil
	}
}

func (x Expectations[ID]) checkStatus(r service.JobRow, j Job) (string, error) {
	if r.Status == "" {
		return "", nil
	}
	got, err := j.statusOrErr()
	if err != nil {
		return "", err
	}
	done, err := service.Reached(got, r.Status)
	if err != nil || done {
		return "", err
	}
	return fmt.Sprintf("job %q is %s", j.Name, got), nil
}

// It proves the order of execution, from the times the provider reports, not a declared
// dependency. A job that has not started holds once the jobs it runs after have completed.
func (x Expectations[ID]) checkRunsAfter(r service.JobRow, j Job, jobs []Job, match jobRefMatcher) (string, error) {
	for _, ref := range r.RunsAfter {
		deps := x.selectJobs(jobs, ref, match)
		if len(deps) == 0 {
			return fmt.Sprintf("no job %q yet", ref), nil
		}
		for _, d := range deps {
			st, err := d.statusOrErr()
			if err != nil {
				return "", err
			}
			switch {
			case j.StartedAt == nil && !st.IsFinal():
				return fmt.Sprintf("job %q is %s", d.Name, st), nil
			case j.StartedAt == nil:
				continue
			case !st.IsFinal() || (d.FinishedAt != nil && d.FinishedAt.After(*j.StartedAt)):
				return "", &step.MismatchError{Expected: "starts after " + d.Name + " completed", Actual: "started before " + d.Name + " completed", Err: fmt.Errorf("%w: %s started before %s completed", ErrNotMet, j.Name, d.Name)}
			}
		}
	}
	return "", nil
}

func (x Expectations[ID]) unlistedJobs(rows []service.JobRow, jobs []Job, match jobRefMatcher) []error {
	var out []error
	for _, j := range jobs {
		listed := false
		for _, r := range rows {
			listed = listed || match(r.Name, j.Name)
		}
		if !listed {
			out = append(out, &step.MismatchError{Expected: "only the jobs in the table", Actual: "job " + j.Name, Err: fmt.Errorf("%w: job %s is not in the table", ErrNotMet, j.Name)})
		}
	}
	return out
}
