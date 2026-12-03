package expect

import (
	"context"
	"errors"

	"github.com/raitonbl/sauron/cli/internal/execution/integration/service"
)

var errNoTrigger = errors.New("triggering a job is not supported")

type jobTrigger[ID comparable] interface {
	// Errors carry the provider's prefix.
	Trigger(ctx context.Context, run ID, jobs []Job, variables []service.Variable) error
}

// UserTriggersJob with variables fails with err at once.
func WithoutTriggerVariables(err error) Option {
	return func(o *options) { o.noTriggerVariables = err }
}

// The workflow the expectations refer to does not change.
func (x Expectations[ID]) UserTriggersJob(ctx context.Context, job string, variables []service.Variable) (context.Context, error) {
	t, ok := x.src.(jobTrigger[ID])
	if !ok {
		return ctx, x.withPrefix(errNoTrigger)
	}
	if variables != nil && x.opts.noTriggerVariables != nil {
		return ctx, x.opts.noTriggerVariables
	}
	var (
		run     ID
		waiting []Job
	)
	err := x.AwaitJobs(ctx, job, func(id ID, jobs []Job) error {
		run, waiting = id, jobs
		return x.allJobs(jobs, x.reached(service.StatusWaiting))
	})
	if err != nil {
		return ctx, err
	}
	if err := t.Trigger(ctx, run, waiting, variables); err != nil {
		return ctx, err
	}
	return ctx, nil
}
