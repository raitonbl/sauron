package gitlab

import (
	"context"
	"fmt"
	"time"

	gl "gitlab.com/gitlab-org/api/client-go"

	"github.com/delfimarime/hecate/cli/internal/kit/expect"
	"github.com/delfimarime/hecate/cli/internal/workflow"
)

// source reads the workflow the expectations refer to from GitLab, for
// expect.Expectations: a pipeline and its jobs.
type source struct {
	e *CI
}

func (s source) Require() error {
	return s.e.Require()
}

func (s source) Run(ctx context.Context) (expect.Run, error) {
	pipeline, err := s.e.Current(ctx)
	if err != nil {
		return expect.Run{}, err //nolint:wrapcheck // the tracker's own error, already prefixed
	}
	p, _, err := s.e.client.Pipelines.GetPipeline(s.e.state.project.ID, pipeline, gl.WithContext(ctx))
	if err != nil {
		return expect.Run{}, fmt.Errorf("gitlab: pipeline %d: %w", pipeline, err)
	}
	st, err := toStatus(p.Status)
	return expect.Run{Status: st, StatusErr: err, Duration: time.Duration(p.Duration) * time.Second}, nil
}

// Jobs reads the pipeline's jobs. How each starts comes from GraphQL, since the REST
// API does not say whether a job is manual once it has been played.
func (s source) Jobs(ctx context.Context, withStart bool) ([]expect.Job, error) {
	pipeline, err := s.e.Current(ctx)
	if err != nil {
		return nil, err //nolint:wrapcheck // the tracker's own error, already prefixed
	}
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
		jobs = append(jobs, toJob(j, manual))
	}
	return jobs, nil
}

// manual reads which jobs of the pipeline are manual, by the pipeline's IID, which is
// read once per pipeline.
func (s source) manual(ctx context.Context, project *gl.Project, pipeline int64) (map[string]bool, error) {
	if s.e.state.iid.pipeline != pipeline {
		p, _, err := s.e.client.Pipelines.GetPipeline(project.ID, pipeline, gl.WithContext(ctx))
		if err != nil {
			return nil, fmt.Errorf("gitlab: pipeline %d: %w", pipeline, err)
		}
		s.e.state.iid.pipeline, s.e.state.iid.iid = pipeline, p.IID
	}
	return s.e.manualJobs(ctx, project, s.e.state.iid.iid)
}

func (s source) Log(ctx context.Context, j expect.Job) (string, error) {
	return s.e.jobLog(ctx, j)
}

func (source) Match(ref, name string) bool {
	return matchesRef(ref, name)
}

// toJob reads a GitLab job in the model. manual is nil when the start is not read.
func toJob(j *gl.Job, manual map[string]bool) expect.Job {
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
		job.Start = workflow.StartAuto
		if isManual {
			job.Start = workflow.StartManual
		}
	}
	return job
}

// Trigger plays every job, each member of a matrix job, with the variables as
// variables: a WAITING job on GitLab is a manual one.
func (s source) Trigger(ctx context.Context, jobs []expect.Job, variables []workflow.Variable) error {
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
			return fmt.Errorf("gitlab: play job %s: %w", j.Name, err)
		}
	}
	return nil
}
