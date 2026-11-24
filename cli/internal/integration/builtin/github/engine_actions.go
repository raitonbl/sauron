package github

import (
	"context"
	"fmt"
	"time"

	gh "github.com/google/go-github/v93/github"

	"github.com/delfimarime/sauron/cli/internal/integration/service"
)

// dispatchSlack is how far before a dispatch a run it caused may be stamped, when
// GitHub does not return the run and Sauron has to find it.
const dispatchSlack = time.Minute

func (e *CI) WorkflowIsStartedOnBranch(ctx context.Context, variables []service.Variable) (context.Context, error) {
	project, err := e.state.requireProject()
	if err != nil {
		return ctx, err
	}
	branch, err := e.StartBranch(e.Worktree, project.GetDefaultBranch())
	if err != nil {
		return ctx, err
	}
	_, err = e.dispatch(ctx, branch, "", variables)
	return ctx, err
}

// GitHub dispatches on a branch, not a commit: it dispatches on the commit's branch,
// and fails if that run runs on another commit.
func (e *CI) WorkflowIsStartedOnCommit(ctx context.Context, variables []service.Variable) (context.Context, error) {
	if _, err := e.state.requireProject(); err != nil {
		return ctx, err
	}
	ref, err := e.StartCommit()
	if err != nil {
		return ctx, err
	}
	run, err := e.dispatch(ctx, ref.Branch, ref.SHA, variables)
	if err != nil || run == 0 {
		return ctx, err
	}
	r, _, err := e.client.Actions.GetWorkflowRunByID(ctx, e.state.owner, e.state.name, run)
	if err != nil {
		return ctx, fmt.Errorf(providerName+": run %d: %w", run, err)
	}
	return ctx, e.CheckHead(run, r.GetHeadSHA(), ref.SHA)
}

// GitHub has no equivalent: a pull request run starts only on a pull request event.
func (e *CI) WorkflowIsStartedOnMergeRequest(ctx context.Context) (context.Context, error) {
	return ctx, fmt.Errorf("%w: GitHub cannot start a workflow on a pull request: push a commit to it instead", ErrUnsupported)
}

// GitHub returns the run; an older Enterprise Server does not, and the run is then found by its
// workflow, branch and, when known, commit, and dispatch returns 0.
func (e *CI) dispatch(ctx context.Context, branch, sha string, variables []service.Variable) (int64, error) {
	wf, err := e.dispatched(ctx)
	if err != nil {
		return 0, err
	}
	sent := time.Now()
	body := gh.CreateWorkflowDispatchEventRequest{Ref: branch, Inputs: inputsOf(variables), ReturnRunDetails: new(true)}
	details, _, err := e.client.Actions.CreateWorkflowDispatchEventByID(ctx, e.state.owner, e.state.name, wf.GetID(), body)
	if err != nil {
		return 0, fmt.Errorf(providerName+": dispatch %q on %q: %w", wf.GetName(), branch, err)
	}
	if run := details.GetWorkflowRunID(); run != 0 {
		return run, e.Started(run, wf.GetName(), details.GetHTMLURL())
	}
	t := search{event: eventDispatch, sha: sha, branch: branch, workflow: wf.GetID(), after: sent.Add(-dispatchSlack)}
	e.Expect(t)
	return 0, nil
}

func (e *CI) dispatched(ctx context.Context) (*gh.Workflow, error) {
	wfs, err := collect(e.client.Actions.ListWorkflowsIter(ctx, e.state.owner, e.state.name, &gh.ListOptions{PerPage: 100}))
	if err != nil {
		return nil, fmt.Errorf(providerName+": workflows: %w", err)
	}
	var active []*gh.Workflow
	var names []string
	for _, wf := range wfs {
		if wf.GetState() == "active" {
			active, names = append(active, wf), append(names, wf.GetName())
		}
	}
	i, err := e.One(names)
	if err != nil {
		return nil, err
	}
	return active[i], nil
}

func inputsOf(variables []service.Variable) map[string]any {
	if variables == nil {
		return nil
	}
	inputs := make(map[string]any, len(variables))
	for _, p := range variables {
		inputs[p.Name] = p.Value
	}
	return inputs
}
