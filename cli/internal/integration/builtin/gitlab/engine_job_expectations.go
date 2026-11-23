package gitlab

import (
	"context"
	"errors"
	"fmt"
	"io"

	gl "gitlab.com/gitlab-org/api/client-go"

	"github.com/delfimarime/sauron/cli/internal/integration/service/expect"
)

// JobShouldHaveAnArtifact implements `Then job "{string}" should have an artifact
// "{string}"`. On GitLab an artifact is a file path in the job's artifacts. It
// waits until the job has finished, since artifacts are uploaded at its end.
func (e *CI) JobShouldHaveAnArtifact(ctx context.Context, job, artifact string) error {
	return e.jobShouldHaveArtifacts(ctx, job, []string{artifact})
}

// JobShouldHaveTheArtifacts implements `Then job "{string}" should have the artifacts {table}`
// and its table with an artifact column.
func (e *CI) JobShouldHaveTheArtifacts(ctx context.Context, job string, artifacts []string) error {
	return e.jobShouldHaveArtifacts(ctx, job, artifacts)
}

func (e *CI) jobShouldHaveArtifacts(ctx context.Context, job string, paths []string) error {
	return e.AwaitJobs(ctx, job, func(_ int64, jobs []expect.Job) (string, bool, error) {
		if pending, done, err := expect.AllFinished(jobs); err != nil || !done {
			return pending, false, err
		}
		var missing []error
		for _, j := range jobs {
			for _, p := range paths {
				_, _, err := e.client.Jobs.DownloadSingleArtifactsFile(e.state.project.ID, j.ID, p, gl.WithContext(ctx))
				switch {
				case errors.Is(err, gl.ErrNotFound):
					missing = append(missing, fmt.Errorf("%w: job %s has no artifact %q", expect.ErrNotMet, j.Name, p))
				case err != nil:
					return "", false, fmt.Errorf("gitlab: artifact %q of job %s: %w", p, j.Name, err)
				}
			}
		}
		return "", true, errors.Join(missing...)
	})
}

// jobLog returns a job's log as far as GitLab has it.
func (e *CI) jobLog(ctx context.Context, j expect.Job) (string, error) {
	r, _, err := e.client.Jobs.GetTraceFile(e.state.project.ID, j.ID, gl.WithContext(ctx))
	if err != nil {
		return "", fmt.Errorf("gitlab: log of job %s: %w", j.Name, err)
	}
	b, err := io.ReadAll(r)
	if err != nil {
		return "", fmt.Errorf("gitlab: log of job %s: %w", j.Name, err)
	}
	return string(b), nil
}
