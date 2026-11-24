package execution

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"time"

	"github.com/cucumber/godog"

	"github.com/delfimarime/sauron/cli/internal/service"
)

// scenarioDecoratorFunc wraps the initializer of a scenario with one concern of the run. It
// registers its Before hooks, lets next register its own, then registers its After
// hooks: godog runs every hook in the order registered, so a decorator's hooks surround
// next's. godog calls the initializer once per scenario, so what a decorator keeps in
// its closure is the scenario's; a suite at a concurrency above 1 calls it from several
// goroutines.
type scenarioDecoratorFunc func(next service.ScenarioInitializer) service.ScenarioInitializer

// decorateInitializer applies decorators, the first outermost.
func decorateInitializer(initializer service.ScenarioInitializer, decorators ...scenarioDecoratorFunc) service.ScenarioInitializer {
	for _, decorator := range slices.Backward(decorators) {
		initializer = decorator(initializer)
	}
	return initializer
}

// chainDecorators is decorators as one, the first outermost.
func chainDecorators(decorators ...scenarioDecoratorFunc) scenarioDecoratorFunc {
	return func(next service.ScenarioInitializer) service.ScenarioInitializer {
		return decorateInitializer(next, decorators...)
	}
}

// withAdmissionCheckDecorator does not call next once admission has ended, so a skipped
// scenario binds no step.
func withAdmissionCheckDecorator(admission context.Context) scenarioDecoratorFunc {
	return func(next service.ScenarioInitializer) service.ScenarioInitializer {
		return func(dir service.FeatureDir, sc *godog.ScenarioContext) {
			if cause := context.Cause(admission); cause != nil {
				sc.Before(func(ctx context.Context, _ *godog.Scenario) (context.Context, error) {
					return ctx, skipped(cause)
				})
				return
			}
			next(dir, sc)
		}
	}
}

// skipped is the error of a scenario that the run stopped admitting, for the admission's cause.
func skipped(cause error) error {
	if errors.Is(cause, errDrained) {
		return cause
	}
	return fmt.Errorf("%w: %w", errSkipped, cause)
}

var errScenarioTimedOut = errors.New("executor: scenario timed out")

// scenarioTimedOut marks the ctx of the After hooks of a scenario whose own timeout ran out.
type scenarioTimedOut struct{}

func timedOut(ctx context.Context) bool {
	return ctx.Value(scenarioTimedOut{}) != nil
}

// withScenarioTimeoutDecorator bounds the scenario by timeout, zero meaning none. Its After
// hook is registered before next's, so the deadline is released and the ctx cut from the
// run's cancellation before them: a scenario that ran out of time or was interrupted still
// cleans up. The deadline's cause tells its own timeout from a deadline of the run's ctx.
func withScenarioTimeoutDecorator(timeout time.Duration) scenarioDecoratorFunc {
	return func(next service.ScenarioInitializer) service.ScenarioInitializer {
		return func(dir service.FeatureDir, sc *godog.ScenarioContext) {
			bounded := context.Context(nil)
			release := context.CancelFunc(func() {})
			sc.Before(func(ctx context.Context, _ *godog.Scenario) (context.Context, error) {
				if timeout > 0 {
					ctx, release = context.WithTimeoutCause(ctx, timeout, errScenarioTimedOut)
					bounded = ctx
				}
				return ctx, nil
			})
			sc.After(func(ctx context.Context, _ *godog.Scenario, _ error) (context.Context, error) {
				ranOut := bounded != nil && errors.Is(context.Cause(bounded), errScenarioTimedOut)
				release()
				ctx = context.WithoutCancel(ctx)
				if ranOut {
					ctx = context.WithValue(ctx, scenarioTimedOut{}, true)
				}
				return ctx, nil
			})
			next(dir, sc)
		}
	}
}
