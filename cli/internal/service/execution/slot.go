package execution

import (
	"context"
	"fmt"
	"sync"

	"github.com/alitto/pond/v2"
	"github.com/cucumber/godog"

	"github.com/raitonbl/sauron/cli/internal/service"
)

// takeSlot holds a worker of slots until release is called. pond cannot drop a queued task, so one
// that an ended admission abandoned is released first and returns as soon as a worker reaches it.
func takeSlot(admission context.Context, slots pond.Pool) (release func(), err error) {
	if cause := context.Cause(admission); cause != nil {
		return nil, skipped(cause)
	}
	taken, done := make(chan struct{}), make(chan struct{})
	release = sync.OnceFunc(func() { close(done) })
	if err := slots.Go(func() { close(taken); <-done }); err != nil {
		return nil, fmt.Errorf("%w: slot: %w", errSetup, err)
	}
	select {
	case <-taken:
		return release, nil
	case <-admission.Done():
		release()
		return nil, skipped(context.Cause(admission))
	}
}

// withSlotDecorator takes a slot of slots in the initializer, not in a Before hook: godog runs
// every Before hook even after one failed, so only not calling next keeps a scenario that got
// no slot from starting and binding steps. The slot goes back after next's After hooks, the
// scenario's cleanup.
func withSlotDecorator(admission context.Context, slots pond.Pool) scenarioDecoratorFunc {
	return func(next service.ScenarioInitializer) service.ScenarioInitializer {
		return func(dir service.FeatureDir, report service.ActivityReporter, sc *godog.ScenarioContext) {
			release, err := takeSlot(admission, slots)
			if err != nil {
				sc.Before(func(ctx context.Context, _ *godog.Scenario) (context.Context, error) {
					return ctx, err
				})
				return
			}
			next(dir, report, sc)
			sc.After(func(ctx context.Context, _ *godog.Scenario, _ error) (context.Context, error) {
				release()
				return ctx, nil
			})
		}
	}
}
