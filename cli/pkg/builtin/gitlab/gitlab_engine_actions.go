package gitlab

import (
	"context"
	"errors"
	"fmt"

	"github.com/cucumber/godog"
	gl "gitlab.com/gitlab-org/api/client-go"

	"github.com/delfimarime/hecate/cli/pkg/sdk/kit/common/expect"
	"github.com/delfimarime/hecate/cli/pkg/sdk/kit/common/table"
	"github.com/delfimarime/hecate/cli/pkg/sdk/workflow"
)

var (
	// ErrNoCommit is returned when a workflow is started on the commit before the
	// scenario made one.
	ErrNoCommit = errors.New("gitlab: no commit: the scenario has not pushed one")
	// ErrCommitNotHead is returned when the pipeline started on the commit runs on
	// another one: GitLab starts pipelines on a branch, and the branch moved on.
	ErrCommitNotHead = errors.New("gitlab: the commit is no longer the head of its branch")
	// ErrNoMergeRequest is returned by a sentence about "the merge request" when the
	// context named none and the scenario opened none.
	ErrNoMergeRequest = errors.New("gitlab: no merge request: the context names none and the scenario opened none")
)

// WorkflowIsStartedOnBranch implements `When the workflow is started on the branch`:
// it creates a pipeline on the branch the scenario works on, or the project's default
// branch when the context names none, with the parameters as variables.
func (e *Engine) WorkflowIsStartedOnBranch(ctx context.Context, params *godog.Table) (context.Context, error) {
	if e.state.project == nil {
		return ctx, ErrNoProject
	}
	branch, err := e.startBranch()
	if err != nil {
		return ctx, err
	}
	p, err := e.createPipeline(ctx, branch, params)
	if err != nil {
		return ctx, err
	}
	return ctx, e.startWorkflow(p.ID, p.Name)
}

// WorkflowIsStartedOnCommit implements `When the workflow is started on the commit`.
// GitLab starts pipelines on a branch, not a commit: it creates one on the commit's
// branch, and fails if that pipeline runs on another commit.
func (e *Engine) WorkflowIsStartedOnCommit(ctx context.Context, params *godog.Table) (context.Context, error) {
	if e.state.project == nil {
		return ctx, ErrNoProject
	}
	ref, _, err := e.gitRef()
	if err != nil {
		return ctx, err
	}
	if ref.SHA == "" || ref.Branch == "" {
		return ctx, ErrNoCommit
	}
	p, err := e.createPipeline(ctx, ref.Branch, params)
	if err != nil {
		return ctx, err
	}
	if err := e.startWorkflow(p.ID, p.Name); err != nil {
		return ctx, err
	}
	if p.SHA != ref.SHA {
		return ctx, fmt.Errorf("%w: pipeline %d runs on %s, not %s", ErrCommitNotHead, p.ID, p.SHA, ref.SHA)
	}
	return ctx, nil
}

// WorkflowIsStartedOnMergeRequest implements `When the workflow is started on the
// merge request`. GitLab's API takes no parameters for it.
func (e *Engine) WorkflowIsStartedOnMergeRequest(ctx context.Context, params *godog.Table) (context.Context, error) {
	if params != nil {
		return ctx, fmt.Errorf("%w: GitLab's API cannot pass parameters to a merge request pipeline", ErrUnsupported)
	}
	if e.state.project == nil {
		return ctx, ErrNoProject
	}
	ref, _, err := e.gitRef()
	if err != nil {
		return ctx, err
	}
	if ref.MergeRequest == 0 {
		return ctx, ErrNoMergeRequest
	}
	p, _, err := e.client.MergeRequests.CreateMergeRequestPipeline(e.state.project.ID, ref.MergeRequest, gl.WithContext(ctx))
	if err != nil {
		return ctx, fmt.Errorf("gitlab: pipeline of merge request !%d: %w", ref.MergeRequest, err)
	}
	return ctx, e.startWorkflow(p.ID, p.Name)
}

// startBranch is the branch a workflow started on the branch runs on: the one the
// repository recorded, or the project's default branch when the context names none.
// A new branch the repository has not created yet fails.
func (e *Engine) startBranch() (string, error) {
	ref, _, err := e.gitRef()
	switch {
	case err != nil:
		return "", err
	case ref.Branch != "":
		return ref.Branch, nil
	}
	if err := e.tree.RequireBranchCreated(); err != nil {
		return "", err //nolint:wrapcheck // the worktree's own error, already prefixed
	}
	return e.state.project.DefaultBranch, nil
}

// createPipeline creates a pipeline on branch, with the parameters as variables.
func (e *Engine) createPipeline(ctx context.Context, branch string, params *godog.Table) (*gl.Pipeline, error) {
	opts := &gl.CreatePipelineOptions{Ref: new(branch)}
	if params != nil {
		vars, err := readParameters(params)
		if err != nil {
			return nil, err
		}
		pv := make([]*gl.PipelineVariableOptions, 0, len(vars))
		for _, v := range vars {
			pv = append(pv, &gl.PipelineVariableOptions{Key: new(v.name), Value: new(v.value)})
		}
		opts.Variables = &pv
	}
	p, _, err := e.client.Pipelines.CreatePipeline(e.state.project.ID, opts, gl.WithContext(ctx))
	if err != nil {
		return nil, fmt.Errorf("gitlab: pipeline on %q: %w", branch, err)
	}
	return p, nil
}

// UserTriggersJob implements `When a user triggers job {{.job}}`. It waits until the
// job exists and is WAITING (manual on GitLab), until ctx ends, and fails at once if
// the job reaches a final status first. It then plays the job, every member of a
// matrix job, with the parameters as variables. The workflow the expectations refer
// to does not change.
func (e *Engine) UserTriggersJob(ctx context.Context, job string, params *godog.Table) (context.Context, error) {
	opts := &gl.PlayJobOptions{}
	if params != nil {
		vars, err := jobVariables(params)
		if err != nil {
			return ctx, err
		}
		opts.JobVariablesAttributes = &vars
	}
	var waiting []expect.Job
	err := e.AwaitJobs(ctx, job, func(jobs []expect.Job) (string, bool, error) {
		waiting = jobs
		return expect.AllReached(jobs, workflow.StatusWaiting)
	})
	if err != nil {
		return ctx, err
	}
	for _, j := range waiting {
		if _, _, err := e.client.Jobs.PlayJob(e.state.project.ID, j.ID, opts, gl.WithContext(ctx)); err != nil {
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
		vars = append(vars, &gl.JobVariableOptions{Key: new(p.name), Value: new(p.value)})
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
