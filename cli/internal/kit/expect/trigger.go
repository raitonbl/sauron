package expect

import (
	"context"
	"errors"

	"github.com/delfimarime/hecate/cli/internal/workflow"
	"github.com/delfimarime/hecate/plugin-sdk/notation"
)

// errNoTrigger is returned by UserTriggersJob when the provider's Source is not a
// Trigger.
var errNoTrigger = errors.New("triggering a job is not supported")

// Trigger is the Source of a provider that can trigger the jobs that wait on a user:
// play a manual job, approve a deployment, resume a suspended step.
type Trigger interface {
	// Trigger triggers every job of jobs, all WAITING, with variables; variables is nil when
	// the sentence has none. Its errors carry the provider's prefix.
	Trigger(ctx context.Context, jobs []Job, variables []workflow.Variable) error
}

// WithoutTriggerVariables is for a provider that triggers jobs without variables:
// UserTriggersJob with variables fails with err at once.
func WithoutTriggerVariables(err error) Option {
	return func(x *Expectations) { x.noTriggerVariables = err }
}

// UserTriggersJob implements `When a user triggers job {{.job}}`, and, with the zero
// Table for none, its `with the variables:` form. It waits until every job the
// reference names is WAITING, until ctx ends, and fails at once if one reaches a final
// status first; it then has the Source trigger them. The workflow the expectations
// refer to does not change.
func (x Expectations) UserTriggersJob(ctx context.Context, job string, variables notation.Table) (context.Context, error) {
	t, ok := x.src.(Trigger)
	if !ok {
		return ctx, x.wrap(errNoTrigger)
	}
	ps, err := workflow.ReadVariables(variables)
	switch {
	case err != nil:
		return ctx, x.wrap(err)
	case ps != nil && x.noTriggerVariables != nil:
		return ctx, x.noTriggerVariables
	}
	var waiting []Job
	err = x.AwaitJobs(ctx, job, func(jobs []Job) (string, bool, error) {
		waiting = jobs
		return allReached(jobs, workflow.StatusWaiting)
	})
	if err != nil {
		return ctx, err
	}
	if err := t.Trigger(ctx, waiting, ps); err != nil {
		return ctx, err //nolint:wrapcheck // the trigger's own error, already prefixed
	}
	return ctx, nil
}
