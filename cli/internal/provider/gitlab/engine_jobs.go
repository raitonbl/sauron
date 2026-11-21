package gitlab

import (
	"context"
	"fmt"
	"strings"

	gl "gitlab.com/gitlab-org/api/client-go"
)

// listJobs returns the latest attempt of every job of the pipeline. Trigger jobs
// (bridges) are not jobs: GitLab lists them apart, and Hecate does not read them.
func (e *Engine) listJobs(ctx context.Context, project *gl.Project, pipeline int64) ([]*gl.Job, error) {
	opts := &gl.ListJobsOptions{PerPage: 100, Page: 1, IncludeRetried: new(false)}
	var all []*gl.Job
	for {
		jobs, resp, err := e.client.Jobs.ListPipelineJobs(project.ID, pipeline, opts, gl.WithContext(ctx))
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
