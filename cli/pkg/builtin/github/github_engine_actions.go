package github

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/cucumber/godog"
	gh "github.com/google/go-github/v93/github"

	"github.com/delfimarime/hecate/cli/pkg/sdk/kit/common/expect"
	"github.com/delfimarime/hecate/cli/pkg/sdk/kit/common/table"
	"github.com/delfimarime/hecate/cli/pkg/sdk/workflow"
)

var (
	// ErrNoCommit is returned when a workflow is started on the commit before the
	// scenario made one.
	ErrNoCommit = errors.New("github: no commit: the scenario has not pushed one")
	// ErrCommitNotHead is returned when the run started on the commit runs on another
	// one: GitHub dispatches on a branch, and the branch moved on.
	ErrCommitNotHead = errors.New("github: the commit is no longer the head of its branch")
	// ErrNoWorkflowFile is returned by a start when no workflow matches.
	ErrNoWorkflowFile = errors.New("github: no active workflow matches")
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
	branch, err := e.startBranch()
	if err != nil {
		return ctx, err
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
	ref, _, err := e.gitRef()
	if err != nil {
		return ctx, err
	}
	if ref.SHA == "" || ref.Branch == "" {
		return ctx, ErrNoCommit
	}
	run, err := e.dispatch(ctx, ref.Branch, ref.SHA, params)
	if err != nil || run == 0 {
		return ctx, err
	}
	r, _, err := e.client.Actions.GetWorkflowRunByID(ctx, e.state.owner, e.state.name, run)
	if err != nil {
		return ctx, fmt.Errorf("github: run %d: %w", run, err)
	}
	if r.GetHeadSHA() != ref.SHA {
		return ctx, fmt.Errorf("%w: run %d runs on %s, not %s", ErrCommitNotHead, run, r.GetHeadSHA(), ref.SHA)
	}
	return ctx, nil
}

// WorkflowIsStartedOnMergeRequest implements `When the workflow is started on the
// merge request`. GitHub has no equivalent: a pull request run starts only on a pull
// request event.
func (e *Engine) WorkflowIsStartedOnMergeRequest(ctx context.Context, _ *godog.Table) (context.Context, error) {
	return ctx, fmt.Errorf("%w: GitHub cannot start a workflow on a pull request: push a commit to it instead", ErrUnsupported)
}

// UserTriggersJob implements `When a user triggers job {{.job}}`. A manual job on
// GitHub is one waiting on an environment's approval: it waits until the job is
// WAITING, until ctx ends, and fails at once if the job reaches a final status first.
// It then approves the run's pending deployments, so every job waiting on those
// environments starts. An approval takes no parameters.
func (e *Engine) UserTriggersJob(ctx context.Context, job string, params *godog.Table) (context.Context, error) {
	if params != nil {
		return ctx, fmt.Errorf("%w: approving a deployment takes no parameters", ErrUnsupported)
	}
	err := e.AwaitJobs(ctx, job, func(jobs []expect.Job) (string, bool, error) {
		return expect.AllReached(jobs, workflow.StatusWaiting)
	})
	if err != nil {
		return ctx, err
	}
	owner, name, run := e.state.owner, e.state.name, e.state.run
	pending, _, err := e.client.Actions.GetPendingDeployments(ctx, owner, name, run)
	if err != nil {
		return ctx, fmt.Errorf("github: pending deployments of run %d: %w", run, err)
	}
	var envs []int64
	for _, d := range pending {
		if d.GetCurrentUserCanApprove() {
			envs = append(envs, d.GetEnvironment().GetID())
		}
	}
	if len(envs) == 0 {
		return ctx, fmt.Errorf("%w: run %d", ErrNoDeployment, run)
	}
	body := gh.PendingDeploymentsRequest{EnvironmentIDs: envs, State: "approved", Comment: "Approved by a Hecate scenario"}
	if _, _, err := e.client.Actions.PendingDeployments(ctx, owner, name, run, body); err != nil {
		return ctx, fmt.Errorf("github: approve the deployments of run %d: %w", run, err)
	}
	return ctx, nil
}

// startBranch is the branch a workflow started on the branch runs on: the one the
// repository recorded, or the default branch when the context names none. A new branch
// the repository has not created yet fails.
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
	return e.state.project.GetDefaultBranch(), nil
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
		return run, e.startWorkflow(run, wf.GetName())
	}
	t := trigger{event: eventDispatch, sha: sha, branch: branch, workflow: wf.GetID(), after: sent.Add(-dispatchSlack)}
	return 0, e.expectRun(t)
}

// dispatched returns the one active workflow the scenario uses.
func (e *Engine) dispatched(ctx context.Context) (*gh.Workflow, error) {
	wfs, _, err := e.client.Actions.ListWorkflows(ctx, e.state.owner, e.state.name, &gh.ListOptions{PerPage: 100})
	if err != nil {
		return nil, fmt.Errorf("github: workflows: %w", err)
	}
	var found []*gh.Workflow
	for _, wf := range wfs.Workflows {
		if wf.GetState() == "active" && e.selects(wf.GetName()) {
			found = append(found, wf)
		}
	}
	switch len(found) {
	case 0:
		return nil, fmt.Errorf("%w: %q", ErrNoWorkflowFile, e.state.workflowName)
	case 1:
		return found[0], nil
	default:
		names := make([]string, 0, len(found))
		for _, wf := range found {
			names = append(names, wf.GetName())
		}
		return nil, fmt.Errorf("%w: %q", ErrAmbiguousWorkflow, names)
	}
}

// readInputs reads a `with parameters:` table as the inputs of a dispatch; nil when
// there is none.
func readInputs(params *godog.Table) (map[string]any, error) {
	if params == nil {
		return nil, nil
	}
	tbl, err := table.Read(params, workflow.ParametersTable...)
	if err != nil {
		return nil, fmt.Errorf("github: %w", err)
	}
	inputs := make(map[string]any, len(tbl.Rows()))
	for _, r := range tbl.Rows() {
		inputs[r.Value(workflow.ColumnName)] = r.Value(workflow.ColumnValue)
	}
	return inputs, nil
}
