package github

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strings"

	gh "github.com/google/go-github/v93/github"

	"github.com/raitonbl/sauron/cli/internal/integration/service"
	"github.com/raitonbl/sauron/cli/internal/integration/service/expect"
	"github.com/raitonbl/sauron/cli/internal/integration/service/workspace"
)

// errNoDeployment is returned when a job waits but its run has no deployment the
// token can approve.
var errNoDeployment = errors.New(providerName + ": the job waits, but its run has no pending deployment to approve")

type source struct {
	e *CI
}

func (s source) Run(ctx context.Context, run int64) (expect.Run, error) {
	r, _, err := s.e.client.Actions.GetWorkflowRunByID(ctx, s.e.state.owner, s.e.state.name, run)
	if err != nil {
		return expect.Run{}, fmt.Errorf(providerName+": run %d: %w", run, err)
	}
	return s.toRun(r), nil
}

// GitHub says a job is manual only while it waits on an approval, so withStart changes nothing.
func (s source) Jobs(ctx context.Context, run int64, _ bool) ([]expect.Job, error) {
	opts := &gh.ListWorkflowJobsOptions{Filter: "latest", PerPage: 100}
	native, err := collect(s.e.client.Actions.ListWorkflowJobsIter(ctx, s.e.state.owner, s.e.state.name, run, opts))
	if err != nil {
		return nil, fmt.Errorf(providerName+": jobs of run %d: %w", run, err)
	}
	jobs := make([]expect.Job, len(native))
	for i, j := range native {
		jobs[i] = s.toJob(j)
	}
	return jobs, nil
}

// GitHub serves a log from a redirect; a log it does not have reads as empty.
func (s source) Log(ctx context.Context, _ int64, j expect.Job, w io.Writer) error {
	u, resp, err := s.e.client.Actions.GetWorkflowJobLogs(ctx, s.e.state.owner, s.e.state.name, j.ID, 2)
	if isNotFound(resp, err) {
		return nil
	}
	if err != nil {
		return fmt.Errorf(providerName+": log of job %s: %w", j.Name, err)
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, u.String(), nil)
	if err != nil {
		return fmt.Errorf(providerName+": log of job %s: %w", j.Name, workspace.Redact(err))
	}
	res, err := s.e.client.Client().Do(req)
	if err != nil {
		return fmt.Errorf(providerName+": log of job %s: %w", j.Name, workspace.Redact(err))
	}
	defer func() { _ = res.Body.Close() }()
	if res.StatusCode != http.StatusOK {
		return fmt.Errorf(providerName+": log of job %s: %s", j.Name, res.Status)
	}
	if _, err := io.Copy(w, res.Body); err != nil {
		return fmt.Errorf(providerName+": log of job %s: %w", j.Name, err)
	}
	return nil
}

func (s source) Match(ref, name string) bool {
	return s.matchesRef(ref, name)
}

// "unit-test" names the job, or every member of a matrix job: GitHub names them
// "unit-test (linux, 18)". "unit-test[linux, 18]" names one member.
func (s source) matchesRef(ref, name string) bool {
	if r := expect.ParseJobRef(ref); r.Member {
		return name == r.Name+" ("+r.Values+")"
	}
	return name == ref || strings.HasPrefix(name, ref+" (")
}

// Its duration, once completed, runs from the start of its latest attempt to its last update.
func (s source) toRun(r *gh.WorkflowRun) expect.Run {
	st, err := s.toStatus(r.GetStatus(), r.GetConclusion())
	run := expect.Run{Status: st, StatusErr: err}
	if r.GetStatus() == statusCompleted && r.RunStartedAt != nil && r.UpdatedAt != nil {
		run.Duration = r.GetUpdatedAt().Sub(r.GetRunStartedAt().Time)
	}
	return run
}

// GitHub stamps a job that has not run yet with a start time; it is dropped, so `runs after`
// reads only real starts. A waiting job starts MANUAL; how any other job starts is not known.
func (s source) toJob(j *gh.WorkflowJob) expect.Job {
	st, err := s.toStatus(j.GetStatus(), j.GetConclusion())
	job := expect.Job{ID: j.GetID(), Name: j.GetName(), Status: st, StatusErr: err}
	if st == service.StatusWaiting {
		job.Start = service.StartManual
	}
	if err == nil && st != service.StatusPending && st != service.StatusWaiting && j.StartedAt != nil {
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
// environment's approval. An approval takes no variables.
func (s source) Trigger(ctx context.Context, run int64, _ []expect.Job, _ []service.Variable) error {
	owner, name := s.e.state.owner, s.e.state.name
	pending, _, err := s.e.client.Actions.GetPendingDeployments(ctx, owner, name, run)
	if err != nil {
		return fmt.Errorf(providerName+": pending deployments of run %d: %w", run, err)
	}
	var envs []int64
	for _, d := range pending {
		if d.GetCurrentUserCanApprove() {
			envs = append(envs, d.GetEnvironment().GetID())
		}
	}
	if len(envs) == 0 {
		return fmt.Errorf("%w: run %d", errNoDeployment, run)
	}
	body := gh.PendingDeploymentsRequest{EnvironmentIDs: envs, State: "approved", Comment: "Approved by a Sauron scenario"}
	if _, _, err := s.e.client.Actions.PendingDeployments(ctx, owner, name, run, body); err != nil {
		return fmt.Errorf(providerName+": approve the deployments of run %d: %w", run, err)
	}
	return nil
}
