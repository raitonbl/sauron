package gitlab

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/cucumber/godog"
	gl "gitlab.com/gitlab-org/api/client-go"

	"github.com/delfimarime/hecate/cli/pkg/sdk/workflow"
)

// ErrUnsupported is returned by a sentence GitLab cannot carry out or report.
var ErrUnsupported = errors.New("gitlab: not supported")

// awaitPipeline watches the current workflow until c is done or fails.
func (a *GitlabAPI) awaitPipeline(ctx context.Context, c check[*gl.Pipeline]) error {
	if err := a.requireWorkflow(); err != nil {
		return err
	}
	return await(ctx, func(ctx context.Context) (*gl.Pipeline, error) {
		project, pipeline, err := a.workflow(ctx)
		if err != nil {
			return nil, err
		}
		p, _, err := a.client.Pipelines.GetPipeline(project.ID, pipeline, gl.WithContext(ctx))
		if err != nil {
			return nil, fmt.Errorf("gitlab: pipeline %d: %w", pipeline, err)
		}
		return p, nil
	}, c)
}

// WorkflowStatusShouldBe implements `Then the workflow status should be {{.status}}`.
func (a *GitlabAPI) WorkflowStatusShouldBe(ctx context.Context, status string) error {
	want, err := workflow.ParseStatus(status)
	if err != nil {
		return fmt.Errorf("gitlab: %w", err)
	}
	return a.awaitPipeline(ctx, func(p *gl.Pipeline) (string, bool, error) {
		got, err := toStatus(p.Status)
		if err != nil {
			return "", false, fmt.Errorf("workflow: %w", err)
		}
		done, err := workflow.Reached(got, want)
		if err != nil {
			return "", false, fmt.Errorf("workflow: %w", err)
		}
		return "the workflow is " + string(got), done, nil
	})
}

// WorkflowShouldTakeAtMost implements `Then the workflow should take at most {{.duration}}`.
// It waits until the workflow has finished.
func (a *GitlabAPI) WorkflowShouldTakeAtMost(ctx context.Context, duration string) error {
	return a.workflowShouldTake(ctx, duration, atMost)
}

// WorkflowShouldTakeAtLeast implements `Then the workflow should take at least {{.duration}}`.
// It waits until the workflow has finished.
func (a *GitlabAPI) WorkflowShouldTakeAtLeast(ctx context.Context, duration string) error {
	return a.workflowShouldTake(ctx, duration, atLeast)
}

func (a *GitlabAPI) workflowShouldTake(ctx context.Context, duration string, bound bound) error {
	limit, err := time.ParseDuration(duration)
	if err != nil {
		return fmt.Errorf("gitlab: duration %q: %w", duration, err)
	}
	return a.awaitPipeline(ctx, func(p *gl.Pipeline) (string, bool, error) {
		done, err := finished("workflow", p.Status)
		if err != nil || !done {
			return "the workflow is " + p.Status, false, err
		}
		return "", true, bound.check("workflow", time.Duration(p.Duration)*time.Second, limit)
	})
}

// WorkflowShouldHaveAnArtifact implements `Then the workflow should have an artifact
// {{.artifact}}`. GitLab stores artifacts on jobs, so it is an error.
func (*GitlabAPI) WorkflowShouldHaveAnArtifact(context.Context, string) error {
	return errWorkflowArtifacts
}

// WorkflowShouldHaveTheArtifacts implements `Then the workflow should have the
// artifacts:`. GitLab stores artifacts on jobs, so it is an error.
func (*GitlabAPI) WorkflowShouldHaveTheArtifacts(context.Context, *godog.Table) error {
	return errWorkflowArtifacts
}

var errWorkflowArtifacts = fmt.Errorf("%w: artifacts belong to jobs on GitLab: check them with `job … should have an artifact …`", ErrUnsupported)

// bound is the side of a duration expectation: at most or at least.
type bound bool

const (
	atMost  bound = true
	atLeast bound = false
)

// check compares what took took with limit.
func (b bound) check(what string, took, limit time.Duration) error {
	switch {
	case b == atMost && took > limit:
		return fmt.Errorf("%w: %s took %s, at most %s expected", ErrNotMet, what, took, limit)
	case b == atLeast && took < limit:
		return fmt.Errorf("%w: %s took %s, at least %s expected", ErrNotMet, what, took, limit)
	default:
		return nil
	}
}
