package github

import (
	"context"
	"errors"
	"fmt"
	"time"

	gh "github.com/google/go-github/v93/github"

	"github.com/delfimarime/hecate/cli/pkg/sdk/kit/common/expect"
	"github.com/delfimarime/hecate/cli/pkg/sdk/kit/common/pattern"
	"github.com/delfimarime/hecate/cli/pkg/sdk/kit/common/watch"
	"github.com/delfimarime/hecate/cli/pkg/sdk/workflow"
)

var (
	// ErrNoWorkflow is returned by an expectation that runs before any action created
	// a workflow run, or caused one.
	ErrNoWorkflow = errors.New("github: no workflow: no action has created or caused one yet")
	// ErrAmbiguousWorkflow is returned when more than one workflow matches: Hecate
	// never picks one.
	ErrAmbiguousWorkflow = errors.New("github: more than one workflow matches: name one with `using workflow`")
	// ErrOtherWorkflow is returned when an action that starts a run gets one whose
	// workflow is not the one `using workflow` names.
	ErrOtherWorkflow = errors.New("github: the started run is not of the workflow the scenario uses")
	// errWorkflowNotYet means the run the last action caused has not appeared yet. A
	// watch keeps waiting on it.
	errWorkflowNotYet = expect.NotYet("no workflow found yet")
)

// GitHub's names for the events that start a run.
const (
	eventPush        = "push"
	eventPullRequest = "pull_request"
	eventDispatch    = "workflow_dispatch"
)

// trigger is how to find the run an action caused: by its event and its head commit,
// created after the action by GitHub's clock; a dispatch also by its workflow and
// branch.
type trigger struct {
	event string
	// sha is the run's head commit; empty for a dispatch on a branch.
	sha string
	// branch and workflow narrow a dispatch.
	branch   string
	workflow int64
	// after is the time of the action; zero when the commit makes the run unique.
	after time.Time
}

// UsingWorkflow implements `Given using workflow {{.name}}`: on GitHub, a workflow is
// a workflow file, and the name is a glob matched against its name (its `name:`, or
// its path when it has none). It selects the run an action caused when it caused
// several, and the workflow a start dispatches.
func (e *Engine) UsingWorkflow(ctx context.Context, name string) (context.Context, error) {
	if err := pattern.ValidPattern(name); err != nil {
		return ctx, fmt.Errorf("github: %w", err)
	}
	e.state.workflowName = name
	return ctx, nil
}

// selects reports whether a run of the workflow named name is the workflow the
// scenario uses.
func (e *Engine) selects(name string) bool {
	return e.state.workflowName == "" || pattern.Matches(e.state.workflowName, name)
}

// startWorkflow makes id the run the expectations refer to, for an action that returns
// the run it created. The Git event the repository recorded before it is spent. The
// run is recorded for cleanup even when its workflow is not the one the scenario uses,
// which fails the action.
func (e *Engine) startWorkflow(id int64, name string) error {
	if err := e.spend(); err != nil {
		return err
	}
	e.state.run, e.state.trigger = id, nil
	e.state.withResource(Resource{Kind: KindWorkflowRun, Owner: e.state.owner, Name: e.state.name, ID: id})
	if !e.selects(name) {
		return fmt.Errorf("%w: run %d is of %q, not %q", ErrOtherWorkflow, id, name, e.state.workflowName)
	}
	return nil
}

// expectRun makes the run t finds the one the expectations refer to, for a start that
// did not return it. The Git event before it is spent.
func (e *Engine) expectRun(t trigger) error {
	if err := e.spend(); err != nil {
		return err
	}
	e.state.run, e.state.trigger = 0, &t
	return nil
}

// spend marks the Git event the repository recorded as followed.
func (e *Engine) spend() error {
	ref, _, err := e.gitRef()
	if err != nil {
		return err
	}
	e.state.seen = ref
	return nil
}

// follow makes the run the last Git event caused the one the expectations refer to,
// when the repository recorded an event the engine has not followed yet.
func (e *Engine) follow() error {
	ref, ok, err := e.gitRef()
	if err != nil || !ok || ref.Event == workflow.EventNone || ref == e.state.seen {
		return err
	}
	e.state.seen = ref
	t := trigger{event: eventPush, sha: ref.SHA}
	if ref.Event == workflow.EventMergeRequest {
		t = trigger{event: eventPullRequest, sha: ref.SHA, after: ref.At}
	}
	e.state.run, e.state.trigger = 0, &t
	return nil
}

// gitRef reads what the repository worked on from the scenario's shared state.
func (e *Engine) gitRef() (workflow.GitRef, bool, error) {
	ref, ok, err := e.shared.GitRef()
	if err != nil {
		return workflow.GitRef{}, false, fmt.Errorf("github: read the Git ref: %w", err)
	}
	return ref, ok, nil
}

// requireWorkflow fails at once when no run can ever be found: there is no project,
// or no action created or caused one.
func (e *Engine) requireWorkflow() error {
	if err := e.follow(); err != nil {
		return err
	}
	switch {
	case e.state.project == nil:
		return ErrNoProject
	case e.state.run == 0 && e.state.trigger == nil:
		return ErrNoWorkflow
	default:
		return nil
	}
}

// workflow returns the run the expectations refer to, looking for the one the last
// action caused if it is not known yet. It returns errWorkflowNotYet while that run
// has not appeared.
func (e *Engine) workflow(ctx context.Context) (int64, error) {
	if err := e.requireWorkflow(); err != nil {
		return 0, err
	}
	if e.state.run == 0 {
		id, err := e.findRun(ctx, *e.state.trigger)
		if err != nil {
			return 0, err
		}
		if id == 0 {
			return 0, errWorkflowNotYet
		}
		e.state.trigger = nil
		e.state.run = id
		e.state.withResource(Resource{Kind: KindWorkflowRun, Owner: e.state.owner, Name: e.state.name, ID: id})
	}
	return e.state.run, nil
}

// findRun looks once for the run t describes. It returns 0 when there is none yet,
// and ErrAmbiguousWorkflow when there is more than one.
func (e *Engine) findRun(ctx context.Context, t trigger) (int64, error) {
	opts := &gh.ListWorkflowRunsOptions{Event: t.event, HeadSHA: t.sha, Branch: t.branch, PerPage: 100}
	runs, _, err := e.client.Actions.ListRepositoryWorkflowRuns(ctx, e.state.owner, e.state.name, opts)
	if err != nil {
		return 0, fmt.Errorf("github: runs of %s %s: %w", t.event, t.sha, err)
	}
	var found []int64
	for _, r := range runs.WorkflowRuns {
		if t.workflow != 0 && r.GetWorkflowID() != t.workflow {
			continue
		}
		if r.GetCreatedAt().Before(t.after) || !e.selects(r.GetName()) {
			continue
		}
		found = append(found, r.GetID())
	}
	switch len(found) {
	case 0:
		return 0, nil
	case 1:
		return found[0], nil
	default:
		return 0, fmt.Errorf("%w: runs %v", ErrAmbiguousWorkflow, found)
	}
}

// WorkflowShouldBeTriggered implements `Then a workflow should be triggered`, and,
// negated, `Then no workflow should be triggered`, which holds if none appears
// before the timeout.
func (e *Engine) WorkflowShouldBeTriggered(ctx context.Context) error {
	if err := e.requireWorkflow(); err != nil {
		return err
	}
	probe := func(ctx context.Context) (string, bool, error) {
		_, err := e.workflow(ctx)
		switch {
		case errors.Is(err, errWorkflowNotYet):
			return err.Error(), false, nil
		case err != nil:
			return "", false, err
		case e.isDenyStatementDefined:
			return "", false, fmt.Errorf("%w: run %d was triggered", ErrNotMet, e.state.run)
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
		return fmt.Errorf("github: %w: %s", err, pending)
	case err != nil:
		return fmt.Errorf("github: %w", err)
	default:
		return nil
	}
}
