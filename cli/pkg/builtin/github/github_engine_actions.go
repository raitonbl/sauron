package github

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/cucumber/godog"
	gh "github.com/google/go-github/v93/github"

	"github.com/delfimarime/hecate/cli/pkg/sdk/workflow"
)

var (
	// ErrNoDeployment is returned when a job waits but its run has no deployment the
	// token can approve.
	ErrNoDeployment = errors.New("github: the job waits, but its run has no pending deployment to approve")
)

// dispatchSlack is how far before a dispatch a run it caused may be stamped, when
// GitHub does not return the run and Hecate has to find it.
const dispatchSlack = time.Minute

// WorkflowIsStartedOnBranch implements `When the workflow is started on the branch`:
// a workflow dispatch on the branch the scenario works on, or the repository's
// default branch when the context names none, with the parameters as inputs.
func (e *Engine) WorkflowIsStartedOnBranch(ctx context.Context, params *godog.Table) (context.Context, error) {
	if e.state.project == nil {
		return ctx, ErrNoProject
	}
	branch, err := e.StartBranch(e.tree, e.state.project.GetDefaultBranch())
	if err != nil {
		return ctx, err //nolint:wrapcheck // the tracker's own error, already prefixed
	}
	_, err = e.dispatch(ctx, branch, "", params)
	return ctx, err
}

// WorkflowIsStartedOnCommit implements `When the workflow is started on the commit`.
// GitHub dispatches on a branch, not a commit: it dispatches on the commit's branch,
// and fails if that run runs on another commit.
func (e *Engine) WorkflowIsStartedOnCommit(ctx context.Context, params *godog.Table) (context.Context, error) {
	if e.state.project == nil {
		return ctx, ErrNoProject
	}
	ref, err := e.StartCommit()
	if err != nil {
		return ctx, err //nolint:wrapcheck // the tracker's own error, already prefixed
	}
	run, err := e.dispatch(ctx, ref.Branch, ref.SHA, params)
	if err != nil || run == 0 {
		return ctx, err
	}
	r, _, err := e.client.Actions.GetWorkflowRunByID(ctx, e.state.owner, e.state.name, run)
	if err != nil {
		return ctx, fmt.Errorf("github: run %d: %w", run, err)
	}
	return ctx, e.CheckHead(run, r.GetHeadSHA(), ref.SHA)
}

// WorkflowIsStartedOnMergeRequest implements `When the workflow is started on the
// merge request`. GitHub has no equivalent: a pull request run starts only on a pull
// request event.
func (e *Engine) WorkflowIsStartedOnMergeRequest(ctx context.Context, _ *godog.Table) (context.Context, error) {
	return ctx, fmt.Errorf("%w: GitHub cannot start a workflow on a pull request: push a commit to it instead", ErrUnsupported)
}

// dispatch starts the workflow the scenario uses on branch, with the parameters as
// inputs, and returns its run. GitHub returns the run; an older Enterprise Server does
// not, and the run is then found by its workflow, branch and, when known, commit, and
// dispatch returns 0.
func (e *Engine) dispatch(ctx context.Context, branch, sha string, params *godog.Table) (int64, error) {
	inputs, err := readInputs(params)
	if err != nil {
		return 0, err
	}
	wf, err := e.dispatched(ctx)
	if err != nil {
		return 0, err
	}
	sent := time.Now()
	body := gh.CreateWorkflowDispatchEventRequest{Ref: branch, Inputs: inputs, ReturnRunDetails: new(true)}
	details, _, err := e.client.Actions.CreateWorkflowDispatchEventByID(ctx, e.state.owner, e.state.name, wf.GetID(), body)
	if err != nil {
		return 0, fmt.Errorf("github: dispatch %q on %q: %w", wf.GetName(), branch, err)
	}
	if run := details.GetWorkflowRunID(); run != 0 {
		return run, e.Started(run, wf.GetName())
	}
	t := trigger{event: eventDispatch, sha: sha, branch: branch, workflow: wf.GetID(), after: sent.Add(-dispatchSlack)}
	return 0, e.Expect(t)
}

// dispatched returns the one active workflow the scenario uses.
func (e *Engine) dispatched(ctx context.Context) (*gh.Workflow, error) {
	wfs, _, err := e.client.Actions.ListWorkflows(ctx, e.state.owner, e.state.name, &gh.ListOptions{PerPage: 100})
	if err != nil {
		return nil, fmt.Errorf("github: workflows: %w", err)
	}
	var active []*gh.Workflow
	var names []string
	for _, wf := range wfs.Workflows {
		if wf.GetState() == "active" {
			active, names = append(active, wf), append(names, wf.GetName())
		}
	}
	i, err := e.One(names)
	if err != nil {
		return nil, err //nolint:wrapcheck // the tracker's own error, already prefixed
	}
	return active[i], nil
}

// readInputs reads a `with parameters:` table as the inputs of a dispatch; nil when
// there is none.
func readInputs(params *godog.Table) (map[string]any, error) {
	ps, err := workflow.ReadParameters(params)
	if err != nil {
		return nil, fmt.Errorf("github: %w", err)
	}
	if ps == nil {
		return nil, nil
	}
	inputs := make(map[string]any, len(ps))
	for _, p := range ps {
		inputs[p.Name] = p.Value
	}
	return inputs, nil
}
