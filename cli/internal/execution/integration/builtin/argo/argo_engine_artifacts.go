package argo

import (
	"context"
	"errors"
	"fmt"
	"slices"

	"github.com/raitonbl/sauron/plugin-sdk/step"

	"github.com/raitonbl/sauron/cli/internal/execution/integration/service"
	"github.com/raitonbl/sauron/cli/internal/execution/integration/service/expect"
)

// Artifacts are checked by name: the workflow's are its global outputs, a step's its
// output artifacts. Both need an artifact repository configured on Argo.

func (e *Engine) WorkflowShouldHaveTheArtifacts(ctx context.Context, artifacts []string) error {
	return e.AwaitWorkflowArtifacts(ctx, artifacts, e.workflowArtifacts)
}

func (e *Engine) JobShouldHaveTheArtifacts(ctx context.Context, job string, names []string) error {
	return e.AwaitFinishedJobs(ctx, job, func(name string, jobs []expect.Job) error {
		wf, err := e.client.Workflow(ctx, name)
		if err != nil {
			return err
		}
		var missing []error
		for _, j := range jobs {
			have := wf.Status.Nodes[j.Key].Outputs.artifactNames()
			for _, n := range names {
				if !slices.Contains(have, n) {
					missing = append(missing, &step.MismatchError{Expected: fmt.Sprintf("artifact %q", n), Actual: "no such artifact", Err: fmt.Errorf("%w: job %s has no artifact %q", expect.ErrNotMet, j.Name, n)})
				}
			}
		}
		return errors.Join(missing...)
	})
}

func (e *Engine) workflowArtifacts(ctx context.Context, name string) ([]string, error) {
	wf, err := e.client.Workflow(ctx, name)
	if err != nil {
		return nil, err
	}
	return wf.Status.Outputs.artifactNames(), nil
}

var errDownloadArtifacts = fmt.Errorf("%w: downloading artifacts", errUnsupported)

func (*Engine) WorkflowArtifact(context.Context, string) (service.Artifact, error) {
	return service.Artifact{}, errDownloadArtifacts
}

func (*Engine) JobArtifact(context.Context, string, string) ([]service.Artifact, error) {
	return nil, errDownloadArtifacts
}

func (*Engine) JobArtifacts(context.Context, string) ([]service.Artifact, error) {
	return nil, errDownloadArtifacts
}
