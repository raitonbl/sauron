package gitlab

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"github.com/cucumber/godog"
	gl "gitlab.com/gitlab-org/api/client-go"

	"github.com/delfimarime/hecate/cli/pkg/sdk/plugin/table"
	"github.com/delfimarime/hecate/cli/pkg/sdk/workflow"
)

// JobsShouldBe implements `Then the jobs should be:`: every listed job exists and
// matches; other jobs may exist.
func (a *GitlabAPI) JobsShouldBe(ctx context.Context, jobs *godog.Table) error {
	return a.jobsShouldBe(ctx, jobs, false)
}

// JobsShouldBeExactly implements `Then the jobs should be exactly:`: no other jobs may
// exist.
func (a *GitlabAPI) JobsShouldBeExactly(ctx context.Context, jobs *godog.Table) error {
	return a.jobsShouldBe(ctx, jobs, true)
}

// jobRow is one row of a jobs table. An empty cell is not checked.
type jobRow struct {
	name      string
	runsAfter []string
	stage     string
	start     workflow.StartMode
	status    workflow.Status
}

// jobsView is what one probe of a jobs table reads: the jobs, and, when a row checks
// start, whether each is manual.
type jobsView struct {
	jobs   []*gl.Job
	manual map[string]bool
}

func (a *GitlabAPI) jobsShouldBe(ctx context.Context, t *godog.Table, exactly bool) error {
	rows, err := readJobRows(t)
	if err != nil {
		return err
	}
	if err := a.requireWorkflow(); err != nil {
		return err
	}
	readStart := false
	for _, r := range rows {
		readStart = readStart || r.start != ""
	}
	var iid int64
	probe := func(ctx context.Context) (jobsView, error) {
		project, pipeline, err := a.workflow(ctx)
		if err != nil {
			return jobsView{}, err
		}
		jobs, err := a.listJobs(ctx, project, pipeline)
		if err != nil || !readStart {
			return jobsView{jobs: jobs}, err
		}
		if iid == 0 {
			p, _, err := a.client.Pipelines.GetPipeline(project.ID, pipeline, gl.WithContext(ctx))
			if err != nil {
				return jobsView{}, fmt.Errorf("gitlab: pipeline %d: %w", pipeline, err)
			}
			iid = p.IID
		}
		manual, err := a.manualJobs(ctx, project, iid)
		return jobsView{jobs: jobs, manual: manual}, err
	}
	return await(ctx, probe, func(v jobsView) (string, bool, error) {
		return checkJobRows(rows, v, exactly)
	})
}

// readJobRows reads and validates a jobs table, by its header.
func readJobRows(t *godog.Table) ([]jobRow, error) {
	tbl, err := table.Read(t, workflow.JobsTable...)
	if err != nil {
		return nil, fmt.Errorf("gitlab: %w", err)
	}
	rows := make([]jobRow, 0, len(tbl.Rows()))
	for _, c := range tbl.Rows() {
		r, err := readJobRow(c)
		if err != nil {
			return nil, fmt.Errorf("gitlab: %w: job %s: %w", table.ErrInvalid, c.Value(workflow.ColumnName), err)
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
			return r, err
		}
	}
	if s := c.Value(workflow.ColumnStatus); s != "" {
		r.status, err = workflow.ParseStatus(s)
	}
	return r, err
}

// checkJobRows checks every row, and, for an exact table, that no other job exists.
// A row that can no longer hold fails the table at once, with every such row named.
func checkJobRows(rows []jobRow, v jobsView, exactly bool) (string, bool, error) {
	var pending []string
	var failed []error
	for _, r := range rows {
		p, err := checkJobRow(r, v)
		switch {
		case err != nil:
			failed = append(failed, fmt.Errorf("job %s: %w", r.name, err))
		case p != "":
			pending = append(pending, p)
		}
	}
	if exactly {
		failed = append(failed, unlistedJobs(rows, v.jobs)...)
	}
	if len(failed) > 0 {
		return "", false, errors.Join(failed...)
	}
	return strings.Join(pending, "; "), len(pending) == 0, nil
}

// checkJobRow checks one row against every job its reference names. It returns what
// it still waits for, or "" once the row holds.
func checkJobRow(r jobRow, v jobsView) (string, error) {
	named := selectJobs(v.jobs, r.name)
	if len(named) == 0 {
		return fmt.Sprintf("no job %q yet", r.name), nil
	}
	for _, j := range named {
		checks := []func() (string, error){
			func() (string, error) { return checkStage(r, j) },
			func() (string, error) { return checkStart(r, j, v.manual) },
			func() (string, error) { return checkStatus(r, j) },
			func() (string, error) { return checkRunsAfter(r, j, v.jobs) },
		}
		for _, c := range checks {
			if p, err := c(); err != nil || p != "" {
				return p, err
			}
		}
	}
	return "", nil
}

func checkStage(r jobRow, j *gl.Job) (string, error) {
	if r.stage != "" && j.Stage != r.stage {
		return "", fmt.Errorf("%w: %s is in stage %q, expected %q", ErrNotMet, j.Name, j.Stage, r.stage)
	}
	return "", nil
}

func checkStart(r jobRow, j *gl.Job, manual map[string]bool) (string, error) {
	if r.start == "" {
		return "", nil
	}
	isManual, ok := manual[j.Name]
	if !ok {
		return fmt.Sprintf("the start of job %q is not known yet", j.Name), nil
	}
	got := workflow.StartAuto
	if isManual {
		got = workflow.StartManual
	}
	if got != r.start {
		return "", fmt.Errorf("%w: %s starts %s, expected %s", ErrNotMet, j.Name, got, r.start)
	}
	return "", nil
}

func checkStatus(r jobRow, j *gl.Job) (string, error) {
	if r.status == "" {
		return "", nil
	}
	got, err := toStatus(j.Status)
	if err != nil {
		return "", err
	}
	done, err := workflow.Reached(got, r.status)
	if err != nil || done {
		return "", err
	}
	return fmt.Sprintf("job %q is %s", j.Name, got), nil
}

// checkRunsAfter checks that j did not start before every job it runs after had
// completed, from the times GitLab reports. A job that has not started holds once
// those jobs have completed. It proves the order of execution, not a declared
// dependency.
func checkRunsAfter(r jobRow, j *gl.Job, jobs []*gl.Job) (string, error) {
	for _, ref := range r.runsAfter {
		deps := selectJobs(jobs, ref)
		if len(deps) == 0 {
			return fmt.Sprintf("no job %q yet", ref), nil
		}
		for _, d := range deps {
			st, err := toStatus(d.Status)
			if err != nil {
				return "", fmt.Errorf("%s: %w", d.Name, err)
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
func unlistedJobs(rows []jobRow, jobs []*gl.Job) []error {
	var out []error
	for _, j := range jobs {
		listed := false
		for _, r := range rows {
			listed = listed || matchesRef(r.name, j.Name)
		}
		if !listed {
			out = append(out, fmt.Errorf("%w: job %s is not in the table", ErrNotMet, j.Name))
		}
	}
	return out
}
