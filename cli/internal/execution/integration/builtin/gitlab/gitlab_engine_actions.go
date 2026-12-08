package gitlab

import (
	"context"
	"errors"
	"fmt"

	gl "gitlab.com/gitlab-org/api/client-go"

	"github.com/raitonbl/sauron/cli/internal/execution/integration/service"
	"github.com/raitonbl/sauron/cli/internal/execution/integration/service/lifecycle"
)

var (
	errNoMergeRequest = errors.New(providerName + ": no merge request: the context names none and the scenario opened none")
)

func (e *CI) WorkflowIsStartedOnBranch(ctx context.Context, variables []service.Variable) (context.Context, error) {
	project, err := e.state.requireProject()
	if err != nil {
		return ctx, err
	}
	branch, err := e.StartBranch(e.Worktree, project.DefaultBranch)
	if err != nil {
		return ctx, err
	}
	p, err := e.createPipeline(ctx, project, branch, variables)
	if err != nil {
		return ctx, err
	}
	return ctx, e.RunStarted(lifecycle.RunCandidate[int64]{ID: p.ID, Name: p.Name, URL: p.WebURL, IID: p.IID})
}

// GitLab starts pipelines on a branch, not a commit: it creates one on the commit's
// branch, and fails if that pipeline runs on another commit.
func (e *CI) WorkflowIsStartedOnCommit(ctx context.Context, variables []service.Variable) (context.Context, error) {
	project, err := e.state.requireProject()
	if err != nil {
		return ctx, err
	}
	ref, err := e.StartCommit()
	if err != nil {
		return ctx, err
	}
	p, err := e.createPipeline(ctx, project, ref.Branch, variables)
	if err != nil {
		return ctx, err
	}
	if err := e.RunStarted(lifecycle.RunCandidate[int64]{ID: p.ID, Name: p.Name, URL: p.WebURL, IID: p.IID}); err != nil {
		return ctx, err
	}
	return ctx, e.CheckHead(p.ID, p.SHA, ref.SHA)
}

func (e *CI) WorkflowIsStartedOnMergeRequest(ctx context.Context) (context.Context, error) {
	project, err := e.state.requireProject()
	if err != nil {
		return ctx, err
	}
	ref := e.GitRef()
	if ref.MergeRequest.ID == 0 {
		return ctx, errNoMergeRequest
	}
	p, _, err := e.client.MergeRequests.CreateMergeRequestPipeline(project.ID, ref.MergeRequest.ID, gl.WithContext(ctx))
	if err != nil {
		return ctx, fmt.Errorf(providerName+": pipeline of merge request !%d: %w", ref.MergeRequest.ID, err)
	}
	return ctx, e.RunStarted(lifecycle.RunCandidate[int64]{ID: p.ID, Name: p.Name, URL: p.WebURL, IID: p.IID})
}

func (e *CI) createPipeline(ctx context.Context, project *gl.Project, branch string, variables []service.Variable) (*gl.Pipeline, error) {
	opts := &gl.CreatePipelineOptions{Ref: new(branch)}
	if variables != nil {
		pv := make([]*gl.PipelineVariableOptions, 0, len(variables))
		for _, p := range variables {
			pv = append(pv, &gl.PipelineVariableOptions{Key: new(p.Name), Value: new(p.Value)})
		}
		opts.Variables = &pv
	}
	p, _, err := e.client.Pipelines.CreatePipeline(project.ID, opts, gl.WithContext(ctx))
	if err != nil {
		return nil, fmt.Errorf(providerName+": pipeline on %q: %w", branch, err)
	}
	return p, nil
}
