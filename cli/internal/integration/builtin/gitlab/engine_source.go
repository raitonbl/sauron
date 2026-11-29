package gitlab

import (
	"context"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"

	gl "gitlab.com/gitlab-org/api/client-go"

	"github.com/raitonbl/sauron/cli/internal/integration/service"
	"github.com/raitonbl/sauron/cli/internal/integration/service/expect"
)

type source struct {
	e *CI
}

func (s source) Run(ctx context.Context, pipeline int64) (expect.Run, error) {
	p, _, err := s.e.client.Pipelines.GetPipeline(s.e.state.project.ID, pipeline, gl.WithContext(ctx))
	if err != nil {
		return expect.Run{}, fmt.Errorf(providerName+": pipeline %d: %w", pipeline, err)
	}
	st, err := toStatus(p.Status)
	return expect.Run{Status: st, StatusErr: err, Duration: time.Duration(p.Duration) * time.Second}, nil
}

// How each starts comes from GraphQL, since the REST API does not say whether a job is manual once it
// has been played.
func (s source) Jobs(ctx context.Context, pipeline int64, withStart bool) ([]expect.Job, error) {
	project := s.e.state.project
	native, err := s.e.listJobs(ctx, project, pipeline)
	if err != nil {
		return nil, err
	}
	var manual map[string]bool
	if withStart {
		if manual, err = s.manual(ctx, project, pipeline); err != nil {
			return nil, err
		}
	}
	jobs := make([]expect.Job, 0, len(native))
	for _, j := range native {
		jobs = append(jobs, s.toJob(j, manual))
	}
	return jobs, nil
}

// The pipeline's IID is read once per pipeline.
func (s source) manual(ctx context.Context, project *gl.Project, pipeline int64) (map[string]bool, error) {
	if s.e.state.pipelineIID.pipeline != pipeline {
		p, _, err := s.e.client.Pipelines.GetPipeline(project.ID, pipeline, gl.WithContext(ctx))
		if err != nil {
			return nil, fmt.Errorf(providerName+": pipeline %d: %w", pipeline, err)
		}
		s.e.state.pipelineIID.pipeline, s.e.state.pipelineIID.iid = pipeline, p.IID
	}
	return s.e.manualJobs(ctx, project, s.e.state.pipelineIID.iid)
}

func (s source) Log(ctx context.Context, _ int64, j expect.Job, w io.Writer) error {
	p := fmt.Sprintf("projects/%d/jobs/%d/trace", s.e.state.project.ID, j.ID)
	req, err := s.e.client.NewRequest(http.MethodGet, p, nil, []gl.RequestOptionFunc{gl.WithContext(ctx)})
	if err == nil {
		_, err = s.e.client.Do(req, w)
	}
	if err != nil {
		return fmt.Errorf(providerName+": log of job %s: %w", j.Name, err)
	}
	return nil
}

func (s source) Match(ref, name string) bool {
	return s.matchesRef(ref, name)
}

// toJob reads a GitLab job in the model. manual is nil when the start is not read.
func (s source) toJob(j *gl.Job, manual map[string]bool) expect.Job {
	st, err := toStatus(j.Status)
	job := expect.Job{
		ID:         j.ID,
		Name:       j.Name,
		Status:     st,
		StatusErr:  err,
		Stage:      j.Stage,
		StartedAt:  j.StartedAt,
		FinishedAt: j.FinishedAt,
		Duration:   time.Duration(j.Duration * float64(time.Second)),
	}
	if isManual, ok := manual[j.Name]; ok {
		job.Start = service.StartAuto
		if isManual {
			job.Start = service.StartManual
		}
	}
	return job
}

// A WAITING job on GitLab is a manual one.
func (s source) Trigger(ctx context.Context, _ int64, jobs []expect.Job, variables []service.Variable) error {
	opts := &gl.PlayJobOptions{}
	if variables != nil {
		vars := make([]*gl.JobVariableOptions, 0, len(variables))
		for _, p := range variables {
			vars = append(vars, &gl.JobVariableOptions{Key: new(p.Name), Value: new(p.Value)})
		}
		opts.JobVariablesAttributes = &vars
	}
	for _, j := range jobs {
		if _, _, err := s.e.client.Jobs.PlayJob(s.e.state.project.ID, j.ID, opts, gl.WithContext(ctx)); err != nil {
			return fmt.Errorf(providerName+": play job %s: %w", j.Name, err)
		}
	}
	return nil
}

// Trigger jobs (bridges) are not jobs: GitLab lists them apart, and Sauron does not read them.
func (e *CI) listJobs(ctx context.Context, project *gl.Project, pipeline int64) ([]*gl.Job, error) {
	opts := &gl.ListJobsOptions{PerPage: 100, IncludeRetried: new(false)}
	jobs, err := gl.ScanAndCollect(func(p gl.PaginationOptionFunc) ([]*gl.Job, *gl.Response, error) {
		return e.client.Jobs.ListPipelineJobs(project.ID, pipeline, opts, gl.WithContext(ctx), p)
	})
	if err != nil {
		return nil, fmt.Errorf(providerName+": jobs of pipeline %d: %w", pipeline, err)
	}
	return jobs, nil
}

// "unit-test" names the job, or every member of a matrix job: GitLab names them
// "unit-test: [linux, 18]". "unit-test[linux, 18]" names one member.
func (s source) matchesRef(ref, name string) bool {
	if r := expect.ParseJobRef(ref); r.Member {
		return name == r.Name+": ["+r.Values+"]"
	}
	return name == ref || strings.HasPrefix(name, ref+": [")
}
