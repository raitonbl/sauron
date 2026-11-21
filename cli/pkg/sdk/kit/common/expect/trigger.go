package expect

import (
	"context"
	"errors"

	"github.com/cucumber/godog"

	"github.com/delfimarime/hecate/cli/pkg/sdk/workflow"
)

// ErrNoTrigger is returned by UserTriggersJob when the provider's Source is not a
// Trigger.
var ErrNoTrigger = errors.New("triggering a job is not supported")

// Trigger is the Source of a provider that can trigger the jobs that wait on a user:
// play a manual job, approve a deployment, resume a suspended step.
type Trigger interface {
	// Trigger triggers every job of jobs, all WAITING, with params; params is nil when
	// the sentence has none. Its errors carry the provider's prefix.
	Trigger(ctx context.Context, jobs []Job, params []workflow.Parameter) error
}

// WithoutTriggerParameters is for a provider that triggers jobs without parameters:
// UserTriggersJob with parameters fails with err at once.
func WithoutTriggerParameters(err error) Option {
	return func(x *Expectations) { x.noTriggerParams = err }
}

// UserTriggersJob implements `When a user triggers job {{.job}}`. It waits until every
// job the reference names is WAITING, until ctx ends, and fails at once if one reaches
// a final status first; it then has the Source trigger them, with the parameters. The
// workflow the expectations refer to does not change.
func (x Expectations) UserTriggersJob(ctx context.Context, job string, params *godog.Table) (context.Context, error) {
	t, ok := x.src.(Trigger)
	switch {
	case !ok:
		return ctx, x.wrap(ErrNoTrigger)
	case params != nil && x.noTriggerParams != nil:
		return ctx, x.noTriggerParams
	}
	ps, err := workflow.ReadParameters(params)
	if err != nil {
		return ctx, x.wrap(err)
	}
	var waiting []Job
	err = x.AwaitJobs(ctx, job, func(jobs []Job) (string, bool, error) {
		waiting = jobs
		return AllReached(jobs, workflow.StatusWaiting)
	})
	if err != nil {
		return ctx, err
	}
	if err := t.Trigger(ctx, waiting, ps); err != nil {
		return ctx, err //nolint:wrapcheck // the trigger's own error, already prefixed
	}
	return ctx, nil
}

