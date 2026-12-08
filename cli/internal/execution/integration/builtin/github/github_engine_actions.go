package github

import (
	"context"
	"fmt"
	"time"

	gh "github.com/google/go-github/v93/github"

	"github.com/raitonbl/sauron/cli/internal/execution/integration/service"
	"github.com/raitonbl/sauron/cli/internal/execution/integration/service/lifecycle"
)

// How far before a dispatch a run it caused may be stamped, when GitHub does not return the run and
// Sauron has to find it.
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
	if err != nil || run == nil {
		return ctx, err
	}
	return ctx, e.CheckHead(run.GetID(), run.GetHeadSHA(), ref.SHA)
}

// GitHub returns the run's ID, which is read for its number; an older Enterprise Server returns none,
// and the run is then found by its workflow, branch and, when known, commit, and dispatch returns nil.
func (e *CI) dispatch(ctx context.Context, branch, sha string, variables []service.Variable) (*gh.WorkflowRun, error) {
	wf, err := e.workflowToDispatch(ctx)
	if err != nil {
		return nil, err
	}
	sent := time.Now()
	body := gh.CreateWorkflowDispatchEventRequest{Ref: branch, Inputs: e.inputsOf(variables), ReturnRunDetails: new(true)}
	details, _, err := e.client.Actions.CreateWorkflowDispatchEventByID(ctx, e.state.owner, e.state.name, wf.GetID(), body)
	if err != nil {
		return nil, fmt.Errorf(providerName+": dispatch %q on %q: %w", wf.GetName(), branch, err)
	}
	id := details.GetWorkflowRunID()
	if id == 0 {
		e.SearchForRun(runQuery{event: eventDispatch, sha: sha, branch: branch, workflow: wf.GetID(), after: sent.Add(-dispatchSlack)})
		return nil, nil
	}
	run, _, readErr := e.client.Actions.GetWorkflowRunByID(ctx, e.state.owner, e.state.name, id)
	// Recorded even when it could not be read, so cleanup still cancels it.
	started := lifecycle.RunCandidate[int64]{ID: id, Name: wf.GetName(), URL: details.GetHTMLURL(), IID: int64(run.GetRunNumber())}
	if err := e.RunStarted(started); err != nil {
		return nil, err
	}
	if readErr != nil {
		return nil, fmt.Errorf(providerName+": run %d: %w", id, readErr)
	}
	return run, nil
}

func (e *CI) workflowToDispatch(ctx context.Context) (*gh.Workflow, error) {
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
	i, err := e.IndexOfUsedWorkflow(names)
	if err != nil {
		return nil, err
	}
	return active[i], nil
}

func (e *CI) inputsOf(variables []service.Variable) map[string]any {
	if variables == nil {
		return nil
	}
	inputs := make(map[string]any, len(variables))
	for _, p := range variables {
		inputs[p.Name] = p.Value
	}
	return inputs
}
