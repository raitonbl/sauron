package expect

import (
	"context"
	"errors"

	"github.com/delfimarime/sauron/cli/internal/integration/service"
)

var errNoTrigger = errors.New("triggering a job is not supported")

type JobTrigger[ID comparable] interface {
	// Errors carry the provider's prefix.
	Trigger(ctx context.Context, run ID, jobs []Job, variables []service.Variable) error
}

// WithoutTriggerVariables is for a provider that triggers jobs without variables:
// UserTriggersJob with variables fails with err at once.
func WithoutTriggerVariables(err error) Option {
	return func(o *options) { o.noTriggerVariables = err }
}

// It waits until every job the reference names is WAITING, until ctx ends, and fails at once
// if one reaches a final status first; it then has the Source trigger them. The workflow the
// expectations refer to does not change.
func (x Expectations[ID]) UserTriggersJob(ctx context.Context, job string, variables []service.Variable) (context.Context, error) {
	t, ok := x.src.(JobTrigger[ID])
	if !ok {
		return ctx, x.wrap(errNoTrigger)
	}
	if variables != nil && x.opts.noTriggerVariables != nil {
		return ctx, x.opts.noTriggerVariables
	}
	var (
		run     ID
		waiting []Job
	)
	err := x.AwaitJobs(ctx, job, func(id ID, jobs []Job) (string, bool, error) {
		run, waiting = id, jobs
		return allJobs(jobs, reached(service.StatusWaiting))
	})
	if err != nil {
		return ctx, err
	}
	if err := t.Trigger(ctx, run, waiting, variables); err != nil {
		return ctx, err
	}
	return ctx, nil
}
