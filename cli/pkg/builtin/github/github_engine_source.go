package github

import (
	"context"
	"fmt"
	"io"
	"net/http"
	"strings"

	gh "github.com/google/go-github/v93/github"

	"github.com/delfimarime/hecate/cli/pkg/sdk/kit/common/expect"
	"github.com/delfimarime/hecate/cli/pkg/sdk/workflow"
)

// source reads the workflow the expectations refer to from GitHub, for
// expect.Expectations: a workflow run and its jobs.
type source struct {
	e *Engine
}

func (s source) Require() error {
	return s.e.Require()
}

func (s source) Run(ctx context.Context) (expect.Run, error) {
	run, err := s.e.Current(ctx)
	if err != nil {
		return expect.Run{}, err //nolint:wrapcheck // the tracker's own error, already prefixed
	}
	r, _, err := s.e.client.Actions.GetWorkflowRunByID(ctx, s.e.state.owner, s.e.state.name, run)
	if err != nil {
		return expect.Run{}, fmt.Errorf("github: run %d: %w", run, err)
	}
	return toRun(r), nil
}

// Jobs reads the jobs of the run's latest attempt. GitHub says a job is manual only
// while it waits on an approval, so withStart changes nothing.
func (s source) Jobs(ctx context.Context, _ bool) ([]expect.Job, error) {
	run, err := s.e.Current(ctx)
	if err != nil {
		return nil, err //nolint:wrapcheck // the tracker's own error, already prefixed
	}
	opts := &gh.ListWorkflowJobsOptions{Filter: "latest", PerPage: 100}
	var jobs []expect.Job
	for {
		page, resp, err := s.e.client.Actions.ListWorkflowJobs(ctx, s.e.state.owner, s.e.state.name, run, opts)
		if err != nil {
			return nil, fmt.Errorf("github: jobs of run %d: %w", run, err)
		}
		for _, j := range page.Jobs {
			jobs = append(jobs, toJob(j))
		}
		if resp == nil || resp.NextPage == 0 {
			return jobs, nil
		}
		opts.Page = resp.NextPage
	}
}

// Log reads a job's log. GitHub serves it from a redirect once the job has finished;
// before that there is none, and the log reads as empty.
func (s source) Log(ctx context.Context, j expect.Job) (string, error) {
	u, resp, err := s.e.client.Actions.GetWorkflowJobLogs(ctx, s.e.state.owner, s.e.state.name, j.ID, 2)
	if isNotFound(resp, err) {
		return "", nil
	}
	if err != nil {
		return "", fmt.Errorf("github: log of job %s: %w", j.Name, err)
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, u.String(), nil)
	if err != nil {
		return "", fmt.Errorf("github: log of job %s: %w", j.Name, err)
	}
	res, err := s.e.client.Client().Do(req)
	if err != nil {
		return "", fmt.Errorf("github: log of job %s: %w", j.Name, err)
	}
	defer func() { _ = res.Body.Close() }()
	if res.StatusCode != http.StatusOK {
		return "", fmt.Errorf("github: log of job %s: %s", j.Name, res.Status)
	}
	b, err := io.ReadAll(res.Body)
	if err != nil {
		return "", fmt.Errorf("github: log of job %s: %w", j.Name, err)
	}
	return string(b), nil
}

func (source) Match(ref, name string) bool {
	return matchesRef(ref, name)
}

// matchesRef reports whether a job reference names the GitHub job called name.
//
// "unit-test" names the job, or every member of a matrix job: GitHub names them
// "unit-test (linux, 18)". "unit-test[linux, 18]" names one member.
func matchesRef(ref, name string) bool {
	if i := strings.IndexByte(ref, '['); i > 0 && strings.HasSuffix(ref, "]") {
		return name == ref[:i]+" ("+ref[i+1:len(ref)-1]+")"
	}
	return name == ref || strings.HasPrefix(name, ref+" (")
}

// toRun reads a GitHub run in the model. Its duration, once completed, runs from the
// start of its latest attempt to its last update.
func toRun(r *gh.WorkflowRun) expect.Run {
	st, err := toStatus(r.GetStatus(), r.GetConclusion())
	run := expect.Run{Status: st, StatusErr: err}
	if r.GetStatus() == statusCompleted && r.RunStartedAt != nil && r.UpdatedAt != nil {
		run.Duration = r.GetUpdatedAt().Sub(r.GetRunStartedAt().Time)
	}
	return run
}

// toJob reads a GitHub job in the model. GitHub stamps a job that has not run yet with
// a start time; it is dropped, so `runs after` reads only real starts. A waiting job
// starts MANUAL; how any other job starts is not known.
func toJob(j *gh.WorkflowJob) expect.Job {
	st, err := toStatus(j.GetStatus(), j.GetConclusion())
	job := expect.Job{ID: j.GetID(), Name: j.GetName(), Status: st, StatusErr: err}
	if st == workflow.StatusWaiting {
		job.Start = workflow.StartManual
	}
	if err == nil && st != workflow.StatusPending && st != workflow.StatusWaiting && j.StartedAt != nil {
		job.StartedAt = new(j.GetStartedAt().Time)
	}
	if j.CompletedAt != nil {
		job.FinishedAt = new(j.GetCompletedAt().Time)
		if job.StartedAt != nil {
			job.Duration = job.FinishedAt.Sub(*job.StartedAt)
		}
	}
	return job
}

// Trigger approves the run's pending deployments the token can approve, so every job
// waiting on those environments starts: a manual job on GitHub is one waiting on an
// environment's approval. An approval takes no parameters.
func (s source) Trigger(ctx context.Context, _ []expect.Job, _ []workflow.Parameter) error {
	run, _ := s.e.Known()
	owner, name := s.e.state.owner, s.e.state.name
	pending, _, err := s.e.client.Actions.GetPendingDeployments(ctx, owner, name, run)
	if err != nil {
		return fmt.Errorf("github: pending deployments of run %d: %w", run, err)
	}
	var envs []int64
	for _, d := range pending {
		if d.GetCurrentUserCanApprove() {
			envs = append(envs, d.GetEnvironment().GetID())
		}
	}
	if len(envs) == 0 {
		return fmt.Errorf("%w: run %d", ErrNoDeployment, run)
	}
	body := gh.PendingDeploymentsRequest{EnvironmentIDs: envs, State: "approved", Comment: "Approved by a Hecate scenario"}
	if _, _, err := s.e.client.Actions.PendingDeployments(ctx, owner, name, run, body); err != nil {
		return fmt.Errorf("github: approve the deployments of run %d: %w", run, err)
	}
	return nil
}
