package gitlab

import (
	"context"
	"errors"
	"fmt"

	"github.com/cucumber/godog"
	gl "gitlab.com/gitlab-org/api/client-go"

	"github.com/delfimarime/hecate/cli/pkg/workflow"
)

var (
	// ErrNoMergeRequest is returned by a sentence about "the merge request" when the
	// context named none and the scenario opened none.
	ErrNoMergeRequest = errors.New("gitlab: no merge request: the context names none and the scenario opened none")
)

// WorkflowIsStartedOnBranch implements `When the workflow is started on the branch`:
// it creates a pipeline on the branch the scenario works on, or the project's default
// branch when the context names none, with the variables.
func (e *CI) WorkflowIsStartedOnBranch(ctx context.Context) (context.Context, error) {
	return e.startOnBranch(ctx, nil)
}

// WorkflowIsStartedOnBranchWithVariables implements `When the workflow is started on
// the branch with the variables:`: the same, with the variables of its table.
func (e *CI) WorkflowIsStartedOnBranchWithVariables(ctx context.Context, variables *godog.Table) (context.Context, error) {
	return e.startOnBranch(ctx, variables)
}

// startOnBranch starts the workflow on the branch, with variables; nil for none.
func (e *CI) startOnBranch(ctx context.Context, variables *godog.Table) (context.Context, error) {
	if e.state.project == nil {
		return ctx, ErrNoProject
	}
	branch, err := e.StartBranch(e.Worktree, e.state.project.DefaultBranch)
	if err != nil {
		return ctx, err //nolint:wrapcheck // the tracker's own error, already prefixed
	}
	p, err := e.createPipeline(ctx, branch, variables)
	if err != nil {
		return ctx, err
	}
	return ctx, e.Started(p.ID, p.Name, p.WebURL)
}

// WorkflowIsStartedOnCommit implements `When the workflow is started on the commit`.
// GitLab starts pipelines on a branch, not a commit: it creates one on the commit's
// branch, and fails if that pipeline runs on another commit.
func (e *CI) WorkflowIsStartedOnCommit(ctx context.Context) (context.Context, error) {
	return e.startOnCommit(ctx, nil)
}

// WorkflowIsStartedOnCommitWithVariables implements `When the workflow is started on
// the commit with the variables:`: the same, with the variables of its table.
func (e *CI) WorkflowIsStartedOnCommitWithVariables(ctx context.Context, variables *godog.Table) (context.Context, error) {
	return e.startOnCommit(ctx, variables)
}

// startOnCommit starts the workflow on the commit, with variables; nil for none.
func (e *CI) startOnCommit(ctx context.Context, variables *godog.Table) (context.Context, error) {
	if e.state.project == nil {
		return ctx, ErrNoProject
	}
	ref, err := e.StartCommit()
	if err != nil {
		return ctx, err //nolint:wrapcheck // the tracker's own error, already prefixed
	}
	p, err := e.createPipeline(ctx, ref.Branch, variables)
	if err != nil {
		return ctx, err
	}
	if err := e.Started(p.ID, p.Name, p.WebURL); err != nil {
		return ctx, err
	}
	return ctx, e.CheckHead(p.ID, p.SHA, ref.SHA)
}

// WorkflowIsStartedOnMergeRequest implements `When the workflow is started on the
// merge request`.
func (e *CI) WorkflowIsStartedOnMergeRequest(ctx context.Context) (context.Context, error) {
	if e.state.project == nil {
		return ctx, ErrNoProject
	}
	ref, err := e.GitRef()
	if err != nil {
		return ctx, err
	}
	if ref.MergeRequest.ID == 0 {
		return ctx, ErrNoMergeRequest
	}
	p, _, err := e.client.MergeRequests.CreateMergeRequestPipeline(e.state.project.ID, ref.MergeRequest.ID, gl.WithContext(ctx))
	if err != nil {
		return ctx, fmt.Errorf("gitlab: pipeline of merge request !%d: %w", ref.MergeRequest.ID, err)
	}
	return ctx, e.Started(p.ID, p.Name, p.WebURL)
}

// createPipeline creates a pipeline on branch, with the variables.
func (e *CI) createPipeline(ctx context.Context, branch string, variables *godog.Table) (*gl.Pipeline, error) {
	opts := &gl.CreatePipelineOptions{Ref: new(branch)}
	if variables != nil {
		ps, err := readVariables(variables)
		if err != nil {
			return nil, err
		}
		pv := make([]*gl.PipelineVariableOptions, 0, len(ps))
		for _, p := range ps {
			pv = append(pv, &gl.PipelineVariableOptions{Key: new(p.Name), Value: new(p.Value)})
		}
		opts.Variables = &pv
	}
	p, _, err := e.client.Pipelines.CreatePipeline(e.state.project.ID, opts, gl.WithContext(ctx))
	if err != nil {
		return nil, fmt.Errorf("gitlab: pipeline on %q: %w", branch, err)
	}
	return p, nil
}

// readVariables reads a `with the variables:` table.
func readVariables(t *godog.Table) ([]workflow.Variable, error) {
	ps, err := workflow.ReadVariables(t)
	if err != nil {
		return nil, fmt.Errorf("gitlab: %w", err)
	}
	return ps, nil
}
