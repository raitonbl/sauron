package github

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"

	gh "github.com/google/go-github/v93/github"

	"github.com/delfimarime/sauron/cli/internal/integration/service"
	"github.com/delfimarime/sauron/cli/internal/integration/service/workspace"
)

// errJobArtifacts is returned by a job artifact check: GitHub ties artifacts to runs.
var errJobArtifacts = fmt.Errorf("%w: artifacts belong to the workflow on GitHub: check them with `the workflow should have an artifact …`", ErrUnsupported)

// WorkflowShouldHaveAnArtifact implements `Then the workflow should have an artifact
// "{string}"`: an artifact of the run, by name, once the run has finished.
func (e *CI) WorkflowShouldHaveAnArtifact(ctx context.Context, artifact string) error {
	return e.AwaitArtifacts(ctx, []string{artifact}, e.artifacts)
}

// WorkflowShouldHaveTheArtifacts implements `Then the workflow should have the
// artifacts {table}` and its table with an artifact column.
func (e *CI) WorkflowShouldHaveTheArtifacts(ctx context.Context, artifacts []string) error {
	return e.AwaitArtifacts(ctx, artifacts, e.artifacts)
}

// artifacts returns the names of the artifacts of run.
func (e *CI) artifacts(ctx context.Context, run int64) ([]string, error) {
	list, err := e.listArtifacts(ctx, run)
	return namesOf(list), err
}

func namesOf(list []*gh.Artifact) []string {
	names := make([]string, len(list))
	for i, a := range list {
		names[i] = a.GetName()
	}
	return names
}

// listArtifacts returns every artifact of run.
func (e *CI) listArtifacts(ctx context.Context, run int64) ([]*gh.Artifact, error) {
	opts := &gh.ListOptions{PerPage: 100}
	var all []*gh.Artifact
	for {
		list, resp, err := e.client.Actions.ListWorkflowRunArtifacts(ctx, e.state.owner, e.state.name, run, opts)
		if err != nil {
			return nil, fmt.Errorf("github: artifacts of run %d: %w", run, err)
		}
		all = append(all, list.Artifacts...)
		if resp == nil || resp.NextPage == 0 {
			return all, nil
		}
		opts.Page = resp.NextPage
	}
}

// JobShouldHaveAnArtifact implements `Then job "{string}" should have an artifact
// "{string}"`. GitHub does not tie artifacts to a job, so it is an error.
func (*CI) JobShouldHaveAnArtifact(context.Context, string, string) error {
	return errJobArtifacts
}

// JobShouldHaveTheArtifacts implements `Then job "{string}" should have the artifacts {table}`.
// GitHub does not tie artifacts to a job, so it is an error.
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
		return namesOf(list), err
	})
	if err != nil {
		return service.Artifact{}, err //nolint:wrapcheck // the expectation names the artifact
	}
	var newest *gh.Artifact
	for _, a := range list {
		if a.GetName() == name && !a.GetExpired() && (newest == nil || a.GetCreatedAt().After(newest.GetCreatedAt().Time)) {
			newest = a
		}
	}
	if newest == nil {
		return service.Artifact{}, fmt.Errorf("github: artifact %q of run %d has expired", name, run)
	}
	id := newest.GetID()
	return service.Artifact{
		Key:    fmt.Sprintf("github:artifact/%d", id),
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
		err = fmt.Errorf("github: artifact %d: %w", id, err)
		if resp == nil || workspace.RetryableStatus(resp.StatusCode) {
			return workspace.Retryable(err)
		}
		return err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, signed.String(), nil)
	if err != nil {
		return fmt.Errorf("github: artifact %d: %w", id, err)
	}
	blob, err := e.downloads.Do(req)
	if err != nil {
		return workspace.Retryable(fmt.Errorf("github: artifact %d: %w", id, workspace.Redact(err)))
	}
	defer func() { _ = blob.Body.Close() }()
	if blob.StatusCode != http.StatusOK {
		err := fmt.Errorf("github: artifact %d: the storage answered %s", id, blob.Status)
		if workspace.RetryableStatus(blob.StatusCode) {
			return workspace.Retryable(err)
		}
		return err
	}
	if _, err := io.Copy(w, retryableReads{blob.Body}); err != nil {
		return fmt.Errorf("github: artifact %d: %w", id, err)
	}
	return nil
}

// retryableReads marks the errors of reading the body, a connection cut short, as
// retryable; an error writing it, such as the size limit, stays unmarked.
type retryableReads struct{ r io.Reader }

func (b retryableReads) Read(p []byte) (int, error) {
	n, err := b.r.Read(p)
	if err != nil && !errors.Is(err, io.EOF) {
		err = workspace.Retryable(err)
	}
	return n, err
}

// JobArtifact is an error: GitHub does not tie artifacts to a job.
func (*CI) JobArtifact(context.Context, string, string) ([]service.Artifact, error) {
	return nil, errJobArtifacts
}

// JobArtifacts is an error: GitHub does not tie artifacts to a job.
func (*CI) JobArtifacts(context.Context, string) ([]service.Artifact, error) {
	return nil, errJobArtifacts
}
