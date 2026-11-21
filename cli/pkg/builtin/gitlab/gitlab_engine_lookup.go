package gitlab

import (
	"context"
	"errors"
	"fmt"
	"time"

	gl "gitlab.com/gitlab-org/api/client-go"

	"github.com/delfimarime/hecate/cli/pkg/sdk/kit/common/expect"
	"github.com/delfimarime/hecate/cli/pkg/sdk/kit/common/pattern"
	"github.com/delfimarime/hecate/cli/pkg/sdk/kit/common/watch"
	"github.com/delfimarime/hecate/cli/pkg/sdk/workflow"
)

var (
	// ErrNoWorkflow is returned by an expectation that runs before any action created
	// a workflow, or caused one.
	ErrNoWorkflow = errors.New("gitlab: no workflow: no action has created or caused one yet")
	// ErrAmbiguousWorkflow is returned when more than one workflow matches the last
	// action. Hecate never picks one.
	ErrAmbiguousWorkflow = errors.New("gitlab: more than one workflow matches the action: name one with `using workflow`")
	// ErrOtherWorkflow is returned when an action that starts a pipeline gets one whose
	// name is not the workflow `using workflow` names.
	ErrOtherWorkflow = errors.New("gitlab: the started pipeline is not the workflow the scenario uses")
	// errWorkflowNotYet means the workflow the last action caused has not appeared yet.
	// A watch keeps waiting on it.
	errWorkflowNotYet = expect.NotYet("no workflow found yet")
)

// GitLab's names for the events that start a pipeline.
const (
	sourcePush         = "push"
	sourceMergeRequest = "merge_request_event"
)

// trigger is how to find the workflow a Git event caused. A push is found by its
// commit, which the scenario made, so the match is unique. A merge request event is
// found among the merge request's own pipelines, by event type and a creation time
// after the event.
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
func (e *Engine) UsingWorkflow(ctx context.Context, name string) (context.Context, error) {
	if err := pattern.ValidPattern(name); err != nil {
		return ctx, fmt.Errorf("gitlab: %w", err)
	}
	e.state.workflowName = name
	return ctx, nil
}

// selects reports whether a pipeline named name is the workflow the scenario uses.
func (e *Engine) selects(name string) bool {
	return e.state.workflowName == "" || pattern.Matches(e.state.workflowName, name)
}

// startWorkflow makes id the workflow the expectations refer to, for an action that
// returns the workflow it created. The Git event the repository recorded before it is
// spent: it no longer names the workflow. The pipeline is recorded for cleanup even
// when its name is not the workflow the scenario uses, which fails the action.
func (e *Engine) startWorkflow(id int64, name string) error {
	ref, _, err := e.gitRef()
	if err != nil {
		return err
	}
	e.state.seen = ref
	e.state.pipeline, e.state.trigger = id, nil
	e.state.withResource(Resource{Kind: KindPipeline, Project: e.state.project.ID, ID: id})
	if !e.selects(name) {
		return fmt.Errorf("%w: pipeline %d is named %q, not %q", ErrOtherWorkflow, id, name, e.state.workflowName)
	}
	return nil
}

// follow makes the workflow the last Git event caused the one the expectations refer
// to, when the repository recorded an event the engine has not followed yet.
func (e *Engine) follow() error {
	ref, ok, err := e.gitRef()
	if err != nil || !ok || ref.Event == workflow.EventNone || ref == e.state.seen {
		return err
	}
	e.state.seen = ref
	t := trigger{sha: ref.SHA}
	if ref.Event == workflow.EventMergeRequest {
		t = trigger{mergeRequest: ref.MergeRequest, after: ref.At}
	}
	e.state.pipeline, e.state.trigger = 0, &t
	return nil
}

// gitRef reads what the repository worked on from the scenario's shared state.
func (e *Engine) gitRef() (workflow.GitRef, bool, error) {
	ref, ok, err := e.shared.GitRef()
	if err != nil {
		return workflow.GitRef{}, false, fmt.Errorf("gitlab: read the Git ref: %w", err)
	}
	return ref, ok, nil
}

// requireWorkflow fails at once when no workflow can ever be found: there is no
// project, or no action created or caused one.
func (e *Engine) requireWorkflow() error {
	if err := e.follow(); err != nil {
		return err
	}
	switch {
	case e.state.project == nil:
		return ErrNoProject
	case e.state.pipeline == 0 && e.state.trigger == nil:
		return ErrNoWorkflow
	default:
		return nil
	}
}

// workflow returns the project and the workflow the expectations refer to, looking
// for the one the last Git action caused if it is not known yet. It returns
// errWorkflowNotYet while that workflow has not appeared.
func (e *Engine) workflow(ctx context.Context) (*gl.Project, int64, error) {
	if err := e.requireWorkflow(); err != nil {
		return nil, 0, err
	}
	if e.state.pipeline == 0 {
		id, err := e.findPipeline(ctx, *e.state.trigger)
		if err != nil {
			return nil, 0, err
		}
		if id == 0 {
			return nil, 0, errWorkflowNotYet
		}
		e.state.trigger = nil
		e.state.pipeline = id
		e.state.withResource(Resource{Kind: KindPipeline, Project: e.state.project.ID, ID: id})
	}
	return e.state.project, e.state.pipeline, nil
}

// findPipeline looks once for the workflow t describes. It returns 0 when there is
// none yet, and ErrAmbiguousWorkflow when there is more than one.
func (e *Engine) findPipeline(ctx context.Context, t trigger) (int64, error) {
	candidates, err := e.candidates(ctx, t)
	if err != nil {
		return 0, err
	}
	var found []int64
	for _, p := range candidates {
		if e.selects(p.Name) {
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
func (e *Engine) candidates(ctx context.Context, t trigger) ([]*gl.PipelineInfo, error) {
	pid := e.state.project.ID
	if t.sha != "" {
		opts := &gl.ListProjectPipelinesOptions{SHA: new(t.sha), Source: new(sourcePush)}
		pipelines, _, err := e.client.Pipelines.ListProjectPipelines(pid, opts, gl.WithContext(ctx))
		if err != nil {
			return nil, fmt.Errorf("gitlab: pipelines of commit %s: %w", t.sha, err)
		}
		return pipelines, nil
	}
	pipelines, _, err := e.client.MergeRequests.ListMergeRequestPipelines(pid, t.mergeRequest, gl.WithContext(ctx))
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
func (e *Engine) WorkflowShouldBeTriggered(ctx context.Context) error {
	if err := e.requireWorkflow(); err != nil {
		return err
	}
	probe := func(ctx context.Context) (string, bool, error) {
		_, _, err := e.workflow(ctx)
		switch {
		case errors.Is(err, errWorkflowNotYet):
			return err.Error(), false, nil
		case err != nil:
			return "", false, err
		case e.isDenyStatementDefined:
			return "", false, fmt.Errorf("%w: pipeline %d was triggered", ErrNotMet, e.state.pipeline)
		default:
			return "", true, nil
		}
	}
	pending, err := watch.Until(ctx, probe)
	expired := errors.Is(err, watch.ErrExpired)
	switch {
	case expired && e.isDenyStatementDefined:
		return nil
	case expired:
		return fmt.Errorf("gitlab: %w: %s", err, pending)
	case err != nil:
		return fmt.Errorf("gitlab: %w", err)
	default:
		return nil
	}
}
