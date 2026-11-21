package gitlab

import (
	"context"
	"errors"
	"fmt"
	"strings"

	gl "gitlab.com/gitlab-org/api/client-go"

	"github.com/delfimarime/hecate/cli/pkg/sdk/plugin/watch"
	"github.com/delfimarime/hecate/cli/pkg/sdk/workflow"
)

// ErrNotMet is returned by an expectation that does not hold.
var ErrNotMet = errors.New("gitlab: expectation not met")

// check looks at what an expectation watches once. pending says what it still waits
// for, done ends the watch, and an error fails the expectation at once.
type check[T any] func(T) (pending string, done bool, err error)

// await watches what probe reads until c is done or fails, or ctx ends. On expiry,
// the error says what c was still waiting for.
func await[T any](ctx context.Context, probe func(context.Context) (T, error), c check[T]) error {
	pending, err := watch.Until(ctx, func(ctx context.Context) (string, bool, error) {
		v, err := probe(ctx)
		if errors.Is(err, errWorkflowNotYet) {
			return err.Error(), false, nil
		}
		if err != nil {
			return "", false, err
		}
		return c(v)
	})
	if errors.Is(err, watch.ErrExpired) && pending != "" {
		return fmt.Errorf("%w: %s", err, pending)
	}
	if err != nil {
		return fmt.Errorf("gitlab: %w", err)
	}
	return nil
}

// listJobs returns the latest attempt of every job of the pipeline. Trigger jobs
// (bridges) are not jobs: GitLab lists them apart, and Hecate does not read them.
func (a *GitlabAPI) listJobs(ctx context.Context, project *gl.Project, pipeline int64) ([]*gl.Job, error) {
	opts := &gl.ListJobsOptions{ListOptions: gl.ListOptions{PerPage: 100, Page: 1}, IncludeRetried: gl.Ptr(false)}
	var all []*gl.Job
	for {
		jobs, resp, err := a.client.Jobs.ListPipelineJobs(project.ID, pipeline, opts, gl.WithContext(ctx))
		if err != nil {
			return nil, fmt.Errorf("gitlab: jobs of pipeline %d: %w", pipeline, err)
		}
		all = append(all, jobs...)
		if resp == nil || resp.NextPage == 0 {
			return all, nil
		}
		opts.Page = resp.NextPage
	}
}

// currentJobs returns the jobs of the workflow the expectations refer to.
func (a *GitlabAPI) currentJobs(ctx context.Context) ([]*gl.Job, error) {
	project, pipeline, err := a.workflow(ctx)
	if err != nil {
		return nil, err
	}
	return a.listJobs(ctx, project, pipeline)
}

// awaitJobs watches the jobs a reference names in the current workflow until c is
// done or fails. It keeps waiting while the workflow has not appeared or no job
// matches the reference.
func (a *GitlabAPI) awaitJobs(ctx context.Context, ref string, c check[[]*gl.Job]) error {
	if err := a.requireWorkflow(); err != nil {
		return err
	}
	return await(ctx, a.currentJobs, func(jobs []*gl.Job) (string, bool, error) {
		named := selectJobs(jobs, ref)
		if len(named) == 0 {
			return fmt.Sprintf("no job %q yet", ref), false, nil
		}
		return c(named)
	})
}

// selectJobs returns the jobs a reference names.
func selectJobs(jobs []*gl.Job, ref string) []*gl.Job {
	var out []*gl.Job
	for _, j := range jobs {
		if matchesRef(ref, j.Name) {
			out = append(out, j)
		}
	}
	return out
}

// matchesRef reports whether a job reference names the GitLab job called name.
//
// "unit-test" names the job, or every member of a matrix job: GitLab names them
// "unit-test: [linux, 18]". "unit-test[linux, 18]" names one member.
func matchesRef(ref, name string) bool {
	if i := strings.IndexByte(ref, '['); i > 0 && strings.HasSuffix(ref, "]") {
		return name == ref[:i]+": "+ref[i:]
	}
	return name == ref || strings.HasPrefix(name, ref+": [")
}

// finished reports whether a job or workflow seen with a native status has stopped
// for good. A WAITING one never will without a user, so it fails at once.
func finished(name, native string) (bool, error) {
	st, err := toStatus(native)
	if err != nil {
		return false, fmt.Errorf("%s: %w", name, err)
	}
	if st == workflow.StatusWaiting {
		return false, fmt.Errorf("%s: %w: %s, waiting for a user", name, workflow.ErrUnexpectedStatus, st)
	}
	return st.IsFinal(), nil
}

// allFinished reports whether every job has stopped for good, and names the first
// that has not.
func allFinished(jobs []*gl.Job) (string, bool, error) {
	for _, j := range jobs {
		done, err := finished("job "+j.Name, j.Status)
		if err != nil {
			return "", false, err
		}
		if !done {
			return fmt.Sprintf("job %q is %s", j.Name, j.Status), false, nil
		}
	}
	return "", true, nil
}

// allReached reports whether every job has reached want, as workflow.Reached defines
// it, and names the first that has not.
func allReached(jobs []*gl.Job, want workflow.Status) (string, bool, error) {
	for _, j := range jobs {
		got, err := toStatus(j.Status)
		if err != nil {
			return "", false, fmt.Errorf("job %s: %w", j.Name, err)
		}
		done, err := workflow.Reached(got, want)
		if err != nil {
			return "", false, fmt.Errorf("job %s: %w", j.Name, err)
		}
		if !done {
			return fmt.Sprintf("job %q is %s", j.Name, got), false, nil
		}
	}
	return "", true, nil
}
