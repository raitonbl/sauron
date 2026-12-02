package runner

import (
	"context"
	"fmt"
	"sync"

	"github.com/alitto/pond/v2"
	"github.com/cucumber/godog"

	"github.com/raitonbl/sauron/cli/internal/execution/service"
)

// Takes the slot in the initializer, not in a Before hook: godog runs every Before hook even after one failed, so only
// not calling next keeps a scenario without a slot from starting and binding steps. The slot goes back after next's
// After hooks, the scenario's cleanup.
type slotDecorator struct {
	admission context.Context
	slots     pond.Pool
}

func (d *slotDecorator) decorate(next scenarioHookRegistrar) scenarioHookRegistrar {
	return func(s *scenarioHookState, dir service.FeatureWorkDirFunc, report service.ActivityReporter, sc *godog.ScenarioContext) {
		release, err := d.takeSlot()
		if err != nil {
			sc.Before(func(ctx context.Context, _ *godog.Scenario) (context.Context, error) {
				return ctx, err
			})
			return
		}
		next(s, dir, report, sc)
		sc.After(func(ctx context.Context, _ *godog.Scenario, _ error) (context.Context, error) {
			release()
			return ctx, nil
		})
	}
}

// Holds a worker of d.slots until release is called. pond cannot drop a queued task, so one
// that an ended d.admission abandoned is released first and returns as soon as a worker reaches it.
func (d *slotDecorator) takeSlot() (release func(), err error) {
	if cause := context.Cause(d.admission); cause != nil {
		return nil, admissionEndedError(cause)
	}
	taken, done := make(chan struct{}), make(chan struct{})
	release = sync.OnceFunc(func() { close(done) })
	if err := d.slots.Go(func() { close(taken); <-done }); err != nil {
		return nil, fmt.Errorf("%w: slot: %w", errSetup, err)
	}
	select {
	case <-taken:
		return release, nil
	case <-d.admission.Done():
		release()
		return nil, admissionEndedError(context.Cause(d.admission))
	}
}
