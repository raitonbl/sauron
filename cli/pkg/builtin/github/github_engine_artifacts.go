package github

import (
	"context"
	"errors"
	"fmt"
	"slices"

	"github.com/cucumber/godog"
	gh "github.com/google/go-github/v93/github"

	"github.com/delfimarime/hecate/cli/pkg/sdk/kit/common/expect"
	"github.com/delfimarime/hecate/cli/pkg/sdk/kit/common/table"
	"github.com/delfimarime/hecate/cli/pkg/sdk/workflow"
)

// errJobArtifacts is returned by a job artifact check: GitHub ties artifacts to runs.
var errJobArtifacts = fmt.Errorf("%w: artifacts belong to the workflow on GitHub: check them with `the workflow should have an artifact …`", ErrUnsupported)

// WorkflowShouldHaveAnArtifact implements `Then the workflow should have an artifact
// {{.artifact}}`: an artifact of the run, by name. It waits until the run has
// finished, since artifacts are uploaded while it runs.
func (e *Engine) WorkflowShouldHaveAnArtifact(ctx context.Context, artifact string) error {
	return e.workflowShouldHaveArtifacts(ctx, []string{artifact})
}

// WorkflowShouldHaveTheArtifacts implements `Then the workflow should have the
// artifacts:` and its table with an artifact column.
func (e *Engine) WorkflowShouldHaveTheArtifacts(ctx context.Context, artifacts *godog.Table) error {
	t, err := table.Read(artifacts, workflow.ArtifactsTable...)
	if err != nil {
		return fmt.Errorf("github: %w", err)
	}
	names := make([]string, 0, len(t.Rows()))
	for _, r := range t.Rows() {
		names = append(names, r.Value(workflow.ColumnArtifact))
	}
	return e.workflowShouldHaveArtifacts(ctx, names)
}

func (e *Engine) workflowShouldHaveArtifacts(ctx context.Context, names []string) error {
	if err := e.requireWorkflow(); err != nil {
		return err
	}
	src := source{e}
	err := expect.Await(ctx, src.Run, func(r expect.Run) (string, bool, error) {
		if r.StatusErr != nil {
			return "", false, fmt.Errorf("workflow: %w", r.StatusErr)
		}
		if done, err := expect.Finished("workflow", r.Status); err != nil || !done {
			return "the workflow is " + string(r.Status), false, err
		}
		have, err := e.artifacts(ctx)
		if err != nil {
			return "", false, err
		}
		var missing []error
		for _, n := range names {
			if !slices.Contains(have, n) {
				missing = append(missing, fmt.Errorf("%w: the workflow has no artifact %q", ErrNotMet, n))
			}
		}
		return "", true, errors.Join(missing...)
	})
	if err != nil {
		return fmt.Errorf("github: %w", err)
	}
	return nil
}

// artifacts returns the names of the run's artifacts.
func (e *Engine) artifacts(ctx context.Context) ([]string, error) {
	opts := &gh.ListOptions{PerPage: 100}
	var names []string
	for {
		list, resp, err := e.client.Actions.ListWorkflowRunArtifacts(ctx, e.state.owner, e.state.name, e.state.run, opts)
		if err != nil {
			return nil, fmt.Errorf("github: artifacts of run %d: %w", e.state.run, err)
		}
		for _, a := range list.Artifacts {
			names = append(names, a.GetName())
		}
		if resp == nil || resp.NextPage == 0 {
			return names, nil
		}
		opts.Page = resp.NextPage
	}
}

// JobShouldHaveAnArtifact implements `Then job {{.job}} should have an artifact
// {{.artifact}}`. GitHub does not tie artifacts to a job, so it is an error.
func (*Engine) JobShouldHaveAnArtifact(context.Context, string, string) error {
	return errJobArtifacts
}

// JobShouldHaveTheArtifacts implements `Then job {{.job}} should have the artifacts:`.
// GitHub does not tie artifacts to a job, so it is an error.
func (*Engine) JobShouldHaveTheArtifacts(context.Context, string, *godog.Table) error {
	return errJobArtifacts
}
