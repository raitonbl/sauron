package gitlab

import (
	"context"
	"errors"
	"fmt"

	gl "gitlab.com/gitlab-org/api/client-go"

	"github.com/delfimarime/hecate/cli/internal/workflow"
	"github.com/delfimarime/hecate/plugin-sdk/notation"
)

var (
	// ErrNoMergeRequest is returned by a sentence about "the merge request" when the
	// context named none and the scenario opened none.
	ErrNoMergeRequest = errors.New("gitlab: no merge request: the context names none and the scenario opened none")
)

// WorkflowIsStartedOnBranch implements `When the workflow is started on the branch`:
// it creates a pipeline on the branch the scenario works on, or the project's default
// branch when the context names none, with the variables.
func (e *CI) WorkflowIsStartedOnBranch(ctx context.Context, variables notation.Table) (context.Context, error) {
	project, err := e.state.requireProject()
	if err != nil {
		return ctx, err
	}
	branch, err := e.StartBranch(e.Worktree, project.DefaultBranch)
	if err != nil {
		return ctx, err //nolint:wrapcheck // the tracker's own error, already prefixed
	}
	p, err := e.createPipeline(ctx, project, branch, variables)
	if err != nil {
		return ctx, err
	}
	return ctx, e.Started(p.ID, p.Name, p.WebURL)
}

// WorkflowIsStartedOnCommit implements `When the workflow is started on the commit`.
// GitLab starts pipelines on a branch, not a commit: it creates one on the commit's
// branch, and fails if that pipeline runs on another commit.
func (e *CI) WorkflowIsStartedOnCommit(ctx context.Context, variables notation.Table) (context.Context, error) {
	project, err := e.state.requireProject()
	if err != nil {
		return ctx, err
	}
	ref, err := e.StartCommit()
	if err != nil {
		return ctx, err //nolint:wrapcheck // the tracker's own error, already prefixed
	}
	p, err := e.createPipeline(ctx, project, ref.Branch, variables)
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
	project, err := e.state.requireProject()
	if err != nil {
		return ctx, err
	}
	ref := e.GitRef()
	if ref.MergeRequest.ID == 0 {
		return ctx, ErrNoMergeRequest
	}
	p, _, err := e.client.MergeRequests.CreateMergeRequestPipeline(project.ID, ref.MergeRequest.ID, gl.WithContext(ctx))
	if err != nil {
		return ctx, fmt.Errorf("gitlab: pipeline of merge request !%d: %w", ref.MergeRequest.ID, err)
	}
	return ctx, e.Started(p.ID, p.Name, p.WebURL)
}

// createPipeline creates a pipeline of project on branch, with the variables.
func (e *CI) createPipeline(ctx context.Context, project *gl.Project, branch string, variables notation.Table) (*gl.Pipeline, error) {
	ps, err := readVariables(variables)
	if err != nil {
		return nil, err
	}
	opts := &gl.CreatePipelineOptions{Ref: new(branch)}
	if ps != nil {
		pv := make([]*gl.PipelineVariableOptions, 0, len(ps))
		for _, p := range ps {
			pv = append(pv, &gl.PipelineVariableOptions{Key: new(p.Name), Value: new(p.Value)})
		}
		opts.Variables = &pv
	}
	p, _, err := e.client.Pipelines.CreatePipeline(project.ID, opts, gl.WithContext(ctx))
	if err != nil {
		return nil, fmt.Errorf("gitlab: pipeline on %q: %w", branch, err)
	}
	return p, nil
}

// readVariables reads a `with the variables:` table.
func readVariables(t notation.Table) ([]workflow.Variable, error) {
	ps, err := workflow.ReadVariables(t)
	if err != nil {
		return nil, fmt.Errorf("gitlab: %w", err)
	}
	return ps, nil
}
