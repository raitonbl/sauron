package gitlab

import (
	"context"
	"errors"
	"fmt"
	"io"
	"regexp"
	"strings"
	"time"

	"github.com/cucumber/godog"
	gl "gitlab.com/gitlab-org/api/client-go"

	"github.com/delfimarime/hecate/cli/pkg/sdk/plugin/table"
	"github.com/delfimarime/hecate/cli/pkg/sdk/workflow"
)

// JobShouldExist implements `Then job {{.job}} should exist`, and, negated, `Then no
// job {{.job}} should exist`.
//
// GitLab creates every job of a pipeline with the pipeline, so once the workflow is
// found the negated form looks once instead of waiting for the timeout.
func (a *GitlabAPI) JobShouldExist(ctx context.Context, job string) error {
	if !a.isDenyStatementDefined {
		return a.awaitJobs(ctx, job, func([]*gl.Job) (string, bool, error) {
			return "", true, nil
		})
	}
	if err := a.requireWorkflow(); err != nil {
		return err
	}
	return await(ctx, a.currentJobs, func(jobs []*gl.Job) (string, bool, error) {
		if named := selectJobs(jobs, job); len(named) > 0 {
			return "", false, fmt.Errorf("%w: job %q exists", ErrNotMet, named[0].Name)
		}
		return "", true, nil
	})
}

// JobStatusShouldBe implements `Then job {{.job}} status should be {{.status}}`. For a
// matrix job, every member must reach the status.
func (a *GitlabAPI) JobStatusShouldBe(ctx context.Context, job, status string) error {
	want, err := workflow.ParseStatus(status)
	if err != nil {
		return fmt.Errorf("gitlab: %w", err)
	}
	return a.awaitJobs(ctx, job, func(jobs []*gl.Job) (string, bool, error) {
		return allReached(jobs, want)
	})
}

// JobShouldTakeAtMost implements `Then job {{.job}} should take at most {{.duration}}`.
// It waits until the job has finished.
func (a *GitlabAPI) JobShouldTakeAtMost(ctx context.Context, job, duration string) error {
	return a.jobShouldTake(ctx, job, duration, atMost)
}

// JobShouldTakeAtLeast implements `Then job {{.job}} should take at least {{.duration}}`.
// It waits until the job has finished.
func (a *GitlabAPI) JobShouldTakeAtLeast(ctx context.Context, job, duration string) error {
	return a.jobShouldTake(ctx, job, duration, atLeast)
}

func (a *GitlabAPI) jobShouldTake(ctx context.Context, job, duration string, bound bound) error {
	limit, err := time.ParseDuration(duration)
	if err != nil {
		return fmt.Errorf("gitlab: duration %q: %w", duration, err)
	}
	return a.awaitJobs(ctx, job, func(jobs []*gl.Job) (string, bool, error) {
		if pending, done, err := allFinished(jobs); err != nil || !done {
			return pending, false, err
		}
		for _, j := range jobs {
			took := time.Duration(j.Duration * float64(time.Second))
			if err := bound.check("job "+j.Name, took, limit); err != nil {
				return "", false, err
			}
		}
		return "", true, nil
	})
}

// JobLogShouldContain implements `Then job {{.job}} log should contain {{.text}}`, and,
// negated, `Then job {{.job}} log should not contain {{.text}}`.
func (a *GitlabAPI) JobLogShouldContain(ctx context.Context, job, text string) error {
	return a.jobLogShould(ctx, job, fmt.Sprintf("contain %q", text), func(log string) bool {
		return strings.Contains(log, text)
	})
}

// JobLogShouldMatch implements `Then job {{.job}} log should match {{.regex}}`, and,
// negated, `Then job {{.job}} log should not match {{.regex}}`.
func (a *GitlabAPI) JobLogShouldMatch(ctx context.Context, job, regex string) error {
	re, err := regexp.Compile(regex)
	if err != nil {
		return fmt.Errorf("gitlab: regex %q: %w", regex, err)
	}
	return a.jobLogShould(ctx, job, fmt.Sprintf("match %q", regex), re.MatchString)
}

// jobLogShould checks every member's log with found. The positive form holds once
// found is true, and fails when the job finished without it. The negated form fails
// once found is true, and holds when the job finished without it.
func (a *GitlabAPI) jobLogShould(ctx context.Context, job, what string, found func(string) bool) error {
	negated := a.isDenyStatementDefined
	return a.awaitJobs(ctx, job, func(jobs []*gl.Job) (string, bool, error) {
		for _, j := range jobs {
			log, err := a.jobLog(ctx, j)
			if err != nil {
				return "", false, err
			}
			if found(log) {
				if negated {
					return "", false, fmt.Errorf("%w: job %s log should not %s", ErrNotMet, j.Name, what)
				}
				continue
			}
			done, err := finished("job "+j.Name, j.Status)
			switch {
			case err != nil:
				return "", false, err
			case !done:
				return fmt.Sprintf("job %q is %s", j.Name, j.Status), false, nil
			case !negated:
				return "", false, fmt.Errorf("%w: job %s finished and its log does not %s", ErrNotMet, j.Name, what)
			}
		}
		return "", true, nil
	})
}

// jobLog returns a job's log as far as GitLab has it.
func (a *GitlabAPI) jobLog(ctx context.Context, j *gl.Job) (string, error) {
	r, _, err := a.client.Jobs.GetTraceFile(a.state.project.ID, j.ID, gl.WithContext(ctx))
	if err != nil {
		return "", fmt.Errorf("gitlab: log of job %s: %w", j.Name, err)
	}
	b, err := io.ReadAll(r)
	if err != nil {
		return "", fmt.Errorf("gitlab: log of job %s: %w", j.Name, err)
	}
	return string(b), nil
}

// JobShouldHaveAnArtifact implements `Then job {{.job}} should have an artifact
// {{.artifact}}`. On GitLab an artifact is a file path in the job's artifacts. It
// waits until the job has finished, since artifacts are uploaded at its end.
func (a *GitlabAPI) JobShouldHaveAnArtifact(ctx context.Context, job, artifact string) error {
	return a.jobShouldHaveArtifacts(ctx, job, []string{artifact})
}

// JobShouldHaveTheArtifacts implements `Then job {{.job}} should have the artifacts:`
// and its table with an artifact column.
func (a *GitlabAPI) JobShouldHaveTheArtifacts(ctx context.Context, job string, artifacts *godog.Table) error {
	t, err := table.Read(artifacts, workflow.ArtifactsTable...)
	if err != nil {
		return fmt.Errorf("gitlab: %w", err)
	}
	paths := make([]string, 0, len(t.Rows()))
	for _, r := range t.Rows() {
		paths = append(paths, r.Value(workflow.ColumnArtifact))
	}
	return a.jobShouldHaveArtifacts(ctx, job, paths)
}

func (a *GitlabAPI) jobShouldHaveArtifacts(ctx context.Context, job string, paths []string) error {
	return a.awaitJobs(ctx, job, func(jobs []*gl.Job) (string, bool, error) {
		if pending, done, err := allFinished(jobs); err != nil || !done {
			return pending, false, err
		}
		var missing []error
		for _, j := range jobs {
			for _, p := range paths {
				_, _, err := a.client.Jobs.DownloadSingleArtifactsFile(a.state.project.ID, j.ID, p, gl.WithContext(ctx))
				switch {
				case errors.Is(err, gl.ErrNotFound):
					missing = append(missing, fmt.Errorf("%w: job %s has no artifact %q", ErrNotMet, j.Name, p))
				case err != nil:
					return "", false, fmt.Errorf("gitlab: artifact %q of job %s: %w", p, j.Name, err)
				}
			}
		}
		return "", true, errors.Join(missing...)
	})
}
