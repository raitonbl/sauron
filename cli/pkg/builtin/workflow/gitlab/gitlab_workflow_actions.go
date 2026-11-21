package gitlab

import (
	"context"
	"errors"
	"fmt"

	"github.com/cucumber/godog"
	gl "gitlab.com/gitlab-org/api/client-go"

	"github.com/delfimarime/hecate/cli/pkg/sdk/plugin/table"
	"github.com/delfimarime/hecate/cli/pkg/sdk/workflow"
)

// WorkflowIsStarted implements `When the workflow is started`: it creates a pipeline
// on the branch the scenario works on, or the project's default branch when the
// context names none, with the parameters as variables.
func (a *GitlabAPI) WorkflowIsStarted(ctx context.Context, params *godog.Table) (context.Context, error) {
	if a.state.project == nil {
		return ctx, ErrNoProject
	}
	ref, err := a.startRef()
	if err != nil {
		return ctx, err
	}
	opts := &gl.CreatePipelineOptions{Ref: gl.Ptr(ref)}
	if params != nil {
		vars, err := readParameters(params)
		if err != nil {
			return ctx, err
		}
		pv := make([]*gl.PipelineVariableOptions, 0, len(vars))
		for _, v := range vars {
			pv = append(pv, &gl.PipelineVariableOptions{Key: gl.Ptr(v.name), Value: gl.Ptr(v.value)})
		}
		opts.Variables = &pv
	}
	p, _, err := a.client.Pipelines.CreatePipeline(a.state.project.ID, opts, gl.WithContext(ctx))
	if err != nil {
		return ctx, fmt.Errorf("gitlab: pipeline on %q: %w", ref, err)
	}
	return ctx, a.startWorkflow(p.ID, p.Name)
}

// startRef is the branch a started workflow runs on.
func (a *GitlabAPI) startRef() (string, error) {
	b, err := a.workingBranch()
	switch {
	case errors.Is(err, ErrNoBranch):
		return a.state.project.DefaultBranch, nil
	case b.isNew():
		return "", fmt.Errorf("%w: %q", ErrBranchNotCreated, b.name)
	default:
		return b.name, nil
	}
}

// NewWorkflowIsRequestedForMergeRequest implements `When a new workflow is requested
// for the merge request`. GitLab's API takes no parameters for it.
func (a *GitlabAPI) NewWorkflowIsRequestedForMergeRequest(ctx context.Context, params *godog.Table) (context.Context, error) {
	if params != nil {
		return ctx, fmt.Errorf("%w: GitLab's API cannot pass parameters to a merge request pipeline", ErrUnsupported)
	}
	if a.state.project == nil {
		return ctx, ErrNoProject
	}
	mr := a.state.mergeRequest
	if mr == nil {
		return ctx, ErrNoMergeRequest
	}
	p, _, err := a.client.MergeRequests.CreateMergeRequestPipeline(a.state.project.ID, mr.IID, gl.WithContext(ctx))
	if err != nil {
		return ctx, fmt.Errorf("gitlab: pipeline of merge request !%d: %w", mr.IID, err)
	}
	return ctx, a.startWorkflow(p.ID, p.Name)
}

// UserTriggersJob implements `When a user triggers job {{.job}}`. It waits until the
// job exists and is WAITING (manual on GitLab), until ctx ends, and fails at once if
// the job reaches a final status first. It then plays the job, every member of a
// matrix job, with the parameters as variables. The workflow the expectations refer
// to does not change.
func (a *GitlabAPI) UserTriggersJob(ctx context.Context, job string, params *godog.Table) (context.Context, error) {
	opts := &gl.PlayJobOptions{}
	if params != nil {
		vars, err := jobVariables(params)
		if err != nil {
			return ctx, err
		}
		opts.JobVariablesAttributes = &vars
	}
	var waiting []*gl.Job
	err := a.awaitJobs(ctx, job, func(jobs []*gl.Job) (string, bool, error) {
		waiting = jobs
		return allReached(jobs, workflow.StatusWaiting)
	})
	if err != nil {
		return ctx, err
	}
	for _, j := range waiting {
		if _, _, err := a.client.Jobs.PlayJob(a.state.project.ID, j.ID, opts, gl.WithContext(ctx)); err != nil {
			return ctx, fmt.Errorf("gitlab: play job %s: %w", j.Name, err)
		}
	}
	return ctx, nil
}

// jobVariables reads a parameters table as the variables of a played job.
func jobVariables(params *godog.Table) ([]*gl.JobVariableOptions, error) {
	ps, err := readParameters(params)
	if err != nil {
		return nil, err
	}
	vars := make([]*gl.JobVariableOptions, 0, len(ps))
	for _, p := range ps {
		vars = append(vars, &gl.JobVariableOptions{Key: gl.Ptr(p.name), Value: gl.Ptr(p.value)})
	}
	return vars, nil
}

// parameter is one row of a parameters table.
type parameter struct {
	name, value string
}

// readParameters reads a `with parameters:` table, by its header.
func readParameters(t *godog.Table) ([]parameter, error) {
	tbl, err := table.Read(t, workflow.ParametersTable...)
	if err != nil {
		return nil, fmt.Errorf("gitlab: %w", err)
	}
	out := make([]parameter, 0, len(tbl.Rows()))
	for _, r := range tbl.Rows() {
		out = append(out, parameter{name: r.Value(workflow.ColumnName), value: r.Value(workflow.ColumnValue)})
	}
	return out, nil
}
