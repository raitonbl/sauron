package github

import (
	"context"
	"fmt"

	"github.com/cucumber/godog"
	gh "github.com/google/go-github/v93/github"
)

// errJobArtifacts is returned by a job artifact check: GitHub ties artifacts to runs.
var errJobArtifacts = fmt.Errorf("%w: artifacts belong to the workflow on GitHub: check them with `the workflow should have an artifact …`", ErrUnsupported)

// WorkflowShouldHaveAnArtifact implements `Then the workflow should have an artifact
// {{.artifact}}`: an artifact of the run, by name, once the run has finished.
func (e *Engine) WorkflowShouldHaveAnArtifact(ctx context.Context, artifact string) error {
	return e.AwaitArtifacts(ctx, []string{artifact}, e.artifacts)
}

// WorkflowShouldHaveTheArtifacts implements `Then the workflow should have the
// artifacts:` and its table with an artifact column.
func (e *Engine) WorkflowShouldHaveTheArtifacts(ctx context.Context, artifacts *godog.Table) error {
	names, err := e.ArtifactNames(artifacts)
	if err != nil {
		return err //nolint:wrapcheck // already prefixed
	}
	return e.AwaitArtifacts(ctx, names, e.artifacts)
}

// artifacts returns the names of the run's artifacts.
func (e *Engine) artifacts(ctx context.Context) ([]string, error) {
	run, _ := e.Known()
	opts := &gh.ListOptions{PerPage: 100}
	var names []string
	for {
		list, resp, err := e.client.Actions.ListWorkflowRunArtifacts(ctx, e.state.owner, e.state.name, run, opts)
		if err != nil {
			return nil, fmt.Errorf("github: artifacts of run %d: %w", run, err)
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
