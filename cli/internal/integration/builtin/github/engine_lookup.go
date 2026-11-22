package github

import (
	"context"
	"errors"
	"fmt"
	"time"

	gh "github.com/google/go-github/v93/github"

	"github.com/delfimarime/sauron/cli/internal/integration/service/lifecycle"
	"github.com/delfimarime/sauron/plugin-sdk/step"
)

// GitHub's names for the events that start a run.
const (
	eventPush        = "push"
	eventPullRequest = "pull_request"
	eventDispatch    = "workflow_dispatch"
)

// search is how to find the run an action caused: by its event and its head commit,
// created after the action by GitHub's clock; a dispatch also by its workflow and
// branch.
type search struct {
	event string
	// sha is the run's head commit; empty for a dispatch on a branch.
	sha string
	// branch and workflow narrow a dispatch.
	branch   string
	workflow int64
	// after is the time of the action; zero when the commit makes the run unique.
	after time.Time
}

// finder finds the runs an action caused, for the engine's lifecycle.Runs. On GitHub, a
// workflow is a workflow file, and `using workflow` matches its name (its `name:`, or
// its path when it has none).
type finder struct {
	e *CI
}

func (f finder) Require() error {
	_, err := f.e.state.requireProject()
	return err
}

func (finder) Search(ref step.GitRef) search {
	if ref.Event == step.EventMergeRequest {
		return search{event: eventPullRequest, sha: ref.SHA, after: ref.At}
	}
	return search{event: eventPush, sha: ref.SHA}
}

// Find lists the runs of t's event and commit created since t, of its workflow when
// it names one.
func (f finder) Find(ctx context.Context, t search) ([]lifecycle.RunCandidate[int64], error) {
	opts := &gh.ListWorkflowRunsOptions{Event: t.event, HeadSHA: t.sha, Branch: t.branch, PerPage: 100}
	list, _, err := f.e.client.Actions.ListRepositoryWorkflowRuns(ctx, f.e.state.owner, f.e.state.name, opts)
	if err != nil {
		return nil, fmt.Errorf("github: runs of %s %s: %w", t.event, t.sha, err)
	}
	var found []lifecycle.RunCandidate[int64]
	for _, r := range list.WorkflowRuns {
		if t.workflow != 0 && r.GetWorkflowID() != t.workflow || r.GetCreatedAt().Before(t.after) {
			continue
		}
		found = append(found, lifecycle.RunCandidate[int64]{ID: r.GetID(), Name: r.GetName(), URL: r.GetHTMLURL()})
	}
	return found, nil
}

// Record makes cleanup cancel run id, unless it has completed by then.
func (f finder) Record(id int64) {
	owner, name := f.e.state.owner, f.e.state.name
	f.e.state.undo.Push(func(ctx context.Context) error {
		run, _, err := f.e.client.Actions.GetWorkflowRunByID(ctx, owner, name, id)
		if err != nil {
			return fmt.Errorf("github: cancel run %d: %w", id, err)
		}
		if run.GetStatus() == statusCompleted {
			return nil
		}
		var accepted *gh.AcceptedError
		if _, err := f.e.client.Actions.CancelWorkflowRunByID(ctx, owner, name, id); err != nil && !errors.As(err, &accepted) {
			return fmt.Errorf("github: cancel run %d: %w", id, err)
		}
		return nil
	})
}
