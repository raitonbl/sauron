package runner

import (
	"context"
	"errors"
	"time"

	"github.com/cucumber/godog"

	"github.com/raitonbl/sauron/cli/internal/execution/service"
)

var errScenarioTimedOut = errors.New("runner: scenario timed out")

// Zero means no timeout. Its After hook is registered before next's, so the deadline is released and the ctx cut from
// the run's cancellation before them: a scenario that ran out of time or was interrupted still cleans up.
// The deadline's cause tells its own timeout from a deadline of the run's ctx.
type timeoutDecorator struct{ timeout time.Duration }

func (d *timeoutDecorator) decorate(next scenarioHookRegistrar) scenarioHookRegistrar {
	return func(s *scenarioHookState, dir service.FeatureWorkDirFunc, report service.ActivityReporter, sc *godog.ScenarioContext) {
		bounded := context.Context(nil)
		release := context.CancelFunc(func() {})
		sc.Before(func(ctx context.Context, _ *godog.Scenario) (context.Context, error) {
			if d.timeout > 0 {
				ctx, release = context.WithTimeoutCause(ctx, d.timeout, errScenarioTimedOut)
				bounded = ctx
			}
			return ctx, nil
		})
		sc.After(func(ctx context.Context, _ *godog.Scenario, _ error) (context.Context, error) {
			s.timedOut = bounded != nil && errors.Is(context.Cause(bounded), errScenarioTimedOut)
			release()
			return context.WithoutCancel(ctx), nil
		})
		next(s, dir, report, sc)
	}
}
