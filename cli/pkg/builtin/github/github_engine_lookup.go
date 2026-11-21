package github

import (
	"context"
	"fmt"
	"time"

	gh "github.com/google/go-github/v93/github"

	"github.com/delfimarime/hecate/cli/pkg/sdk/kit/common/runs"
	"github.com/delfimarime/hecate/cli/pkg/sdk/workflow"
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

// finder finds the runs an action caused, for the engine's runs.Tracker. On GitHub, a
// workflow is a workflow file, and `using workflow` matches its name (its `name:`, or
// its path when it has none).
type finder struct {
	e *Engine
}

func (f finder) Require() error {
	if f.e.state.project == nil {
		return ErrNoProject
	}
	return nil
}

func (finder) Trigger(ref workflow.GitRef) trigger {
	if ref.Event == workflow.EventMergeRequest {
		return trigger{event: eventPullRequest, sha: ref.SHA, after: ref.At}
	}
	return trigger{event: eventPush, sha: ref.SHA}
}

// Find lists the runs of t's event and commit created since t, of its workflow when
// it names one.
func (f finder) Find(ctx context.Context, t trigger) ([]runs.Run[int64], error) {
	opts := &gh.ListWorkflowRunsOptions{Event: t.event, HeadSHA: t.sha, Branch: t.branch, PerPage: 100}
	list, _, err := f.e.client.Actions.ListRepositoryWorkflowRuns(ctx, f.e.state.owner, f.e.state.name, opts)
	if err != nil {
		return nil, fmt.Errorf("github: runs of %s %s: %w", t.event, t.sha, err)
	}
	var found []runs.Run[int64]
	for _, r := range list.WorkflowRuns {
		if t.workflow != 0 && r.GetWorkflowID() != t.workflow || r.GetCreatedAt().Before(t.after) {
			continue
		}
		found = append(found, runs.Run[int64]{ID: r.GetID(), Name: r.GetName()})
	}
	return found, nil
}

func (f finder) Record(id int64) {
	f.e.state.withResource(Resource{Kind: KindWorkflowRun, Owner: f.e.state.owner, Name: f.e.state.name, ID: id})
}
