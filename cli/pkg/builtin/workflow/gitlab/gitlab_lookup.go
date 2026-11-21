package gitlab

import (
	"context"
	"errors"
	"fmt"
	"time"

	gl "gitlab.com/gitlab-org/api/client-go"

	"github.com/delfimarime/hecate/cli/pkg/sdk/plugin/watch"
	"github.com/delfimarime/hecate/cli/pkg/sdk/workflow"
)

var (
	// ErrAmbiguousWorkflow is returned when more than one workflow matches the last
	// action. Hecate never picks one.
	ErrAmbiguousWorkflow = errors.New("gitlab: more than one workflow matches the action: name one with `using workflow`")
	// ErrOtherWorkflow is returned when an action that starts a pipeline gets one whose
	// name is not the workflow `using workflow` names.
	ErrOtherWorkflow = errors.New("gitlab: the started pipeline is not the workflow the scenario uses")
	// errWorkflowNotYet means the workflow the last action caused has not appeared yet.
	// A watch keeps waiting on it.
	errWorkflowNotYet = errors.New("no workflow found yet")
)

// GitLab's names for the events that start a pipeline.
const (
	sourcePush         = "push"
	sourceMergeRequest = "merge_request_event"
)

// trigger is how to find the workflow a Git action caused. A push is found by its
// commit, which the scenario made, so the match is unique. A merge request is found
// among its own pipelines, by event type and a creation time after the action.
type trigger struct {
	// sha is the commit a push made; empty for a merge request action.
	sha string
	// mergeRequest is the IID of the merge request whose pipeline is expected.
	mergeRequest int64
	// after is GitLab's time of the action: the merge request's or the commit's
	// creation, so the local clock never matters.
	after time.Time
}

// UsingWorkflow implements `Given using workflow {{.name}}`: on GitLab, a workflow is
// a pipeline, and the name is a glob matched against the pipeline's name, which
// `workflow:name` sets in .gitlab-ci.yml. It selects the workflow an action caused when
// it caused several.
func (a *GitlabAPI) UsingWorkflow(ctx context.Context, name string) (context.Context, error) {
	if err := workflow.ValidPattern(name); err != nil {
		return ctx, fmt.Errorf("gitlab: %w", err)
	}
	a.state.workflowName = name
	return ctx, nil
}

// selects reports whether a pipeline named name is the workflow the scenario uses.
func (a *GitlabAPI) selects(name string) bool {
	return a.state.workflowName == "" || workflow.Matches(a.state.workflowName, name)
}

// startWorkflow makes id the workflow the expectations refer to, for an action that
// returns the workflow it created. The pipeline is recorded for cleanup even when its
// name is not the workflow the scenario uses, which fails the action.
func (a *GitlabAPI) startWorkflow(id int64, name string) error {
	a.state.pipeline, a.state.trigger = id, nil
	a.state.withResource(Resource{Kind: KindPipeline, Project: a.state.project.ID, ID: id})
	if !a.selects(name) {
		return fmt.Errorf("%w: pipeline %d is named %q, not %q", ErrOtherWorkflow, id, name, a.state.workflowName)
	}
	return nil
}

// expectWorkflow makes the workflow t finds the one the expectations refer to, for a
// Git action that does not return it.
func (a *GitlabAPI) expectWorkflow(t trigger) {
	a.state.pipeline, a.state.trigger = 0, &t
}

// requireWorkflow fails at once when no workflow can ever be found: there is no
// project, or no action created one.
func (a *GitlabAPI) requireWorkflow() error {
	switch {
	case a.state.project == nil:
		return ErrNoProject
	case a.state.pipeline == 0 && a.state.trigger == nil:
		return ErrNoWorkflow
	default:
		return nil
	}
}

// workflow returns the project and the workflow the expectations refer to, looking
// for the one the last Git action caused if it is not known yet. It returns
// errWorkflowNotYet while that workflow has not appeared.
func (a *GitlabAPI) workflow(ctx context.Context) (*gl.Project, int64, error) {
	if err := a.requireWorkflow(); err != nil {
		return nil, 0, err
	}
	if a.state.pipeline == 0 {
		id, err := a.findPipeline(ctx, *a.state.trigger)
		if err != nil {
			return nil, 0, err
		}
		if id == 0 {
			return nil, 0, errWorkflowNotYet
		}
		a.state.trigger = nil
		a.state.pipeline = id
		a.state.withResource(Resource{Kind: KindPipeline, Project: a.state.project.ID, ID: id})
	}
	return a.state.project, a.state.pipeline, nil
}

// findPipeline looks once for the workflow t describes. It returns 0 when there is
// none yet, and ErrAmbiguousWorkflow when there is more than one.
func (a *GitlabAPI) findPipeline(ctx context.Context, t trigger) (int64, error) {
	candidates, err := a.candidates(ctx, t)
	if err != nil {
		return 0, err
	}
	var found []int64
	for _, p := range candidates {
		if a.selects(p.Name) {
			found = append(found, p.ID)
		}
	}
	switch len(found) {
	case 0:
		return 0, nil
	case 1:
		return found[0], nil
	default:
		return 0, fmt.Errorf("%w: pipelines %v", ErrAmbiguousWorkflow, found)
	}
}

// candidates lists the pipelines the action of t may have caused: the push pipelines of
// its commit, or the merge request pipelines created since it.
func (a *GitlabAPI) candidates(ctx context.Context, t trigger) ([]*gl.PipelineInfo, error) {
	pid := a.state.project.ID
	if t.sha != "" {
		opts := &gl.ListProjectPipelinesOptions{SHA: gl.Ptr(t.sha), Source: gl.Ptr(sourcePush)}
		pipelines, _, err := a.client.Pipelines.ListProjectPipelines(pid, opts, gl.WithContext(ctx))
		if err != nil {
			return nil, fmt.Errorf("gitlab: pipelines of commit %s: %w", t.sha, err)
		}
		return pipelines, nil
	}
	pipelines, _, err := a.client.MergeRequests.ListMergeRequestPipelines(pid, t.mergeRequest, gl.WithContext(ctx))
	if err != nil {
		return nil, fmt.Errorf("gitlab: pipelines of merge request !%d: %w", t.mergeRequest, err)
	}
	var since []*gl.PipelineInfo
	for _, p := range pipelines {
		if p.Source == sourceMergeRequest && p.CreatedAt != nil && !p.CreatedAt.Before(t.after) {
			since = append(since, p)
		}
	}
	return since, nil
}

// WorkflowShouldBeTriggered implements `Then a workflow should be triggered`, and,
// negated, `Then no workflow should be triggered`, which holds if none appears
// before the timeout.
func (a *GitlabAPI) WorkflowShouldBeTriggered(ctx context.Context) error {
	if err := a.requireWorkflow(); err != nil {
		return err
	}
	probe := func(ctx context.Context) (string, bool, error) {
		_, _, err := a.workflow(ctx)
		switch {
		case errors.Is(err, errWorkflowNotYet):
			return err.Error(), false, nil
		case err != nil:
			return "", false, err
		case a.isDenyStatementDefined:
			return "", false, fmt.Errorf("%w: pipeline %d was triggered", ErrNotMet, a.state.pipeline)
		default:
			return "", true, nil
		}
	}
	pending, err := watch.Until(ctx, probe)
	expired := errors.Is(err, watch.ErrExpired)
	switch {
	case expired && a.isDenyStatementDefined:
		return nil
	case expired:
		return fmt.Errorf("gitlab: %w: %s", err, pending)
	case err != nil:
		return fmt.Errorf("gitlab: %w", err)
	default:
		return nil
	}
}
