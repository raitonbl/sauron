package github

import (
	"context"
	"errors"
	"fmt"
	"time"

	gh "github.com/google/go-github/v93/github"

	"github.com/raitonbl/sauron/plugin-sdk/step"

	"github.com/raitonbl/sauron/cli/internal/execution/integration/service/lifecycle"
)

const (
	eventPush        = "push"
	eventPullRequest = "pull_request"
	eventDispatch    = "workflow_dispatch"
)

// A run is found by its event and head commit, created after the action by GitHub's clock; a dispatch
// also by its workflow and branch.
type runQuery struct {
	event string
	// The run's head commit; empty for a dispatch on a branch.
	sha      string
	branch   string
	workflow int64
	// The time of the action; zero when the commit makes the run unique.
	after time.Time
}

// On GitHub, a workflow is a workflow file, and `using workflow` matches its name (its `name:`, or its
// path when it has none).
type runFinder struct {
	e *CI
}

func (f runFinder) Require() error {
	_, err := f.e.state.requireProject()
	return err
}

func (runFinder) QueryFor(ref step.GitRef) runQuery {
	if ref.Event == step.EventMergeRequest {
		return runQuery{event: eventPullRequest, sha: ref.SHA, after: ref.At}
	}
	return runQuery{event: eventPush, sha: ref.SHA}
}

func (f runFinder) Find(ctx context.Context, t runQuery) ([]lifecycle.RunCandidate[int64], error) {
	opts := &gh.ListWorkflowRunsOptions{Event: t.event, HeadSHA: t.sha, Branch: t.branch, PerPage: 100}
	runs, err := collect(f.e.client.Actions.ListRepositoryWorkflowRunsIter(ctx, f.e.state.owner, f.e.state.name, opts))
	if err != nil {
		return nil, fmt.Errorf(providerName+": runs of %s %s: %w", t.event, t.sha, err)
	}
	var found []lifecycle.RunCandidate[int64]
	for _, r := range runs {
		if t.workflow != 0 && r.GetWorkflowID() != t.workflow || r.GetCreatedAt().Before(t.after) {
			continue
		}
		found = append(found, lifecycle.RunCandidate[int64]{ID: r.GetID(), Name: r.GetName(), URL: r.GetHTMLURL(), IID: int64(r.GetRunNumber())})
	}
	return found, nil
}

// Makes cleanup cancel run id, unless it has completed by then.
func (f runFinder) Record(id int64) {
	owner, name := f.e.state.owner, f.e.state.name
	f.e.state.undo.Push(func(ctx context.Context) error {
		run, _, err := f.e.client.Actions.GetWorkflowRunByID(ctx, owner, name, id)
		if err != nil {
			return fmt.Errorf(providerName+": cancel run %d: %w", id, err)
		}
		if run.GetStatus() == statusCompleted {
			return nil
		}
		var accepted *gh.AcceptedError
		if _, err := f.e.client.Actions.CancelWorkflowRunByID(ctx, owner, name, id); err != nil && !errors.As(err, &accepted) {
			return fmt.Errorf(providerName+": cancel run %d: %w", id, err)
		}
		return nil
	})
}
