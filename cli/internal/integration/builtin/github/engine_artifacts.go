package github

import (
	"context"
	"fmt"
	"io"
	"net/http"

	gh "github.com/google/go-github/v93/github"

	"github.com/raitonbl/sauron/cli/internal/integration/service"
	"github.com/raitonbl/sauron/cli/internal/integration/service/workspace"
)

// GitHub ties artifacts to runs, not to jobs.
var errJobArtifacts = fmt.Errorf("%w: artifacts belong to the workflow on GitHub: check them with `the workflow should have an artifact …`", errUnsupported)

func (e *CI) WorkflowShouldHaveTheArtifacts(ctx context.Context, artifacts []string) error {
	return e.AwaitArtifacts(ctx, artifacts, e.artifacts)
}

func (e *CI) artifacts(ctx context.Context, run int64) ([]string, error) {
	list, err := e.listArtifacts(ctx, run)
	return e.namesOf(list), err
}

func (e *CI) namesOf(list []*gh.Artifact) []string {
	names := make([]string, len(list))
	for i, a := range list {
		names[i] = a.GetName()
	}
	return names
}

func (e *CI) listArtifacts(ctx context.Context, run int64) ([]*gh.Artifact, error) {
	list, err := collect(e.client.Actions.ListWorkflowRunArtifactsIter(ctx, e.state.owner, e.state.name, run, &gh.ListOptions{PerPage: 100}))
	if err != nil {
		return nil, fmt.Errorf(providerName+": artifacts of run %d: %w", run, err)
	}
	return list, nil
}

func (*CI) JobShouldHaveTheArtifacts(context.Context, string, []string) error {
	return errJobArtifacts
}

// WorkflowArtifact is the artifact name of the run the scenario follows, once the run
// has finished: the newest of that name that has not expired.
func (e *CI) WorkflowArtifact(ctx context.Context, name string) (service.Artifact, error) {
	var run int64
	var list []*gh.Artifact
	err := e.AwaitArtifacts(ctx, []string{name}, func(ctx context.Context, id int64) ([]string, error) {
		var err error
		run = id
		list, err = e.listArtifacts(ctx, id)
		return e.namesOf(list), err
	})
	if err != nil {
		return service.Artifact{}, err
	}
	var newest *gh.Artifact
	for _, a := range list {
		if a.GetName() == name && !a.GetExpired() && (newest == nil || a.GetCreatedAt().After(newest.GetCreatedAt().Time)) {
			newest = a
		}
	}
	if newest == nil {
		return service.Artifact{}, fmt.Errorf(providerName+": artifact %q of run %d has expired", name, run)
	}
	id := newest.GetID()
	return service.Artifact{
		Key:    fmt.Sprintf(providerName+":artifact/%d", id),
		Name:   name + ".zip",
		Size:   newest.GetSizeInBytes(),
		Digest: newest.GetDigest(),
		Fetch:  func(ctx context.Context, w io.Writer) error { return e.fetchArtifact(ctx, id, w) },
	}, nil
}

// fetchArtifact streams artifact id into w from the URL GitHub signs for it, asked anew on
// each attempt since it expires. The signed URL is fetched with the plain client: the
// token must not reach the storage.
func (e *CI) fetchArtifact(ctx context.Context, id int64, w io.Writer) error {
	signed, resp, err := e.client.Actions.DownloadArtifact(ctx, e.state.owner, e.state.name, id, 1)
	if err != nil {
		err = fmt.Errorf(providerName+": artifact %d: %w", id, err)
		if resp == nil || resp.Response == nil {
			return workspace.Retryable(err)
		}
		return workspace.StatusError(resp.StatusCode, err)
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, signed.String(), nil)
	if err != nil {
		return fmt.Errorf(providerName+": artifact %d: %w", id, workspace.Redact(err))
	}
	blob, err := e.downloads.Do(req)
	if err != nil {
		return workspace.Retryable(fmt.Errorf(providerName+": artifact %d: %w", id, workspace.Redact(err)))
	}
	defer func() { _ = blob.Body.Close() }()
	if blob.StatusCode != http.StatusOK {
		return workspace.StatusError(blob.StatusCode, fmt.Errorf(providerName+": artifact %d: the storage answered %s", id, blob.Status))
	}
	if _, err := io.Copy(w, workspace.RetryableReads(blob.Body)); err != nil {
		return fmt.Errorf(providerName+": artifact %d: %w", id, err)
	}
	return nil
}

func (*CI) JobArtifact(context.Context, string, string) ([]service.Artifact, error) {
	return nil, errJobArtifacts
}

func (*CI) JobArtifacts(context.Context, string) ([]service.Artifact, error) {
	return nil, errJobArtifacts
}
