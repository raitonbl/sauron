package gitlab

import (
	"context"
	"errors"
	"fmt"

	"github.com/cucumber/godog"
	gl "gitlab.com/gitlab-org/api/client-go"

	"github.com/delfimarime/hecate/cli/pkg/sdk/workflow"
)

var (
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
	branch, err := e.StartBranch(e.tree, e.state.project.DefaultBranch)
	if err != nil {
		return ctx, err //nolint:wrapcheck // the tracker's own error, already prefixed
	}
	p, err := e.createPipeline(ctx, branch, params)
	if err != nil {
		return ctx, err
	}
	return ctx, e.Started(p.ID, p.Name)
}

// WorkflowIsStartedOnCommit implements `When the workflow is started on the commit`.
// GitLab starts pipelines on a branch, not a commit: it creates one on the commit's
// branch, and fails if that pipeline runs on another commit.
func (e *Engine) WorkflowIsStartedOnCommit(ctx context.Context, params *godog.Table) (context.Context, error) {
	if e.state.project == nil {
		return ctx, ErrNoProject
	}
	ref, err := e.StartCommit()
	if err != nil {
		return ctx, err //nolint:wrapcheck // the tracker's own error, already prefixed
	}
	p, err := e.createPipeline(ctx, ref.Branch, params)
	if err != nil {
		return ctx, err
	}
	if err := e.Started(p.ID, p.Name); err != nil {
		return ctx, err
	}
	return ctx, e.CheckHead(p.ID, p.SHA, ref.SHA)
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
	ref, err := e.GitRef()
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
	return ctx, e.Started(p.ID, p.Name)
}

// createPipeline creates a pipeline on branch, with the parameters as variables.
func (e *Engine) createPipeline(ctx context.Context, branch string, params *godog.Table) (*gl.Pipeline, error) {
	opts := &gl.CreatePipelineOptions{Ref: new(branch)}
	if params != nil {
		ps, err := readParameters(params)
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

// readParameters reads a `with parameters:` table.
func readParameters(t *godog.Table) ([]workflow.Parameter, error) {
	ps, err := workflow.ReadParameters(t)
	if err != nil {
		return nil, fmt.Errorf("gitlab: %w", err)
	}
	return ps, nil
}
