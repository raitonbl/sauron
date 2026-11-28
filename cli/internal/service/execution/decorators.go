package execution

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"time"

	"github.com/cucumber/godog"

	"github.com/raitonbl/sauron/cli/internal/service"
)

// scenarioRun is one scenario's state, shared by the decorators of its chain: chain makes one
// per call of the initializer, so no decorator keeps a scenario's state in its own value.
type scenarioRun struct {
	// pickle and scenario name the scenario; scenarioLifecycle.finish writes them in the
	// scenario's first Before hook, so every decorator inside it may read them.
	pickle   *godog.Scenario
	scenario service.Scenario
	// traceID is the scenario's trace, "" when its span has none; spanDecorator writes it in
	// the scenario's Before hook.
	traceID string
	// started is when the scenario started, zero when it never did.
	started time.Time
	// step is the 1-based number of the last step that ran and was not skipped, and stepStatus
	// how it ended.
	step       int
	stepStatus service.StepStatus
	// cancelled says whether the run was cancelled when the first step that did not pass
	// finished; scenarioLifecycle decides it at the cleanup when no step failed.
	cancelled bool
	// undefined is the text of the scenario's first undefined step.
	undefined string
	// lastStep says that the last step's hooks ran.
	lastStep bool
	// pending is the result of a scenario whose cleanup ran before its last step's hooks.
	pending *service.ScenarioResult
}

// scenarioHooks registers the hooks of one scenario, whose state is s.
type scenarioHooks func(s *scenarioRun, dir service.FeatureDir, report service.ActivityReporter, sc *godog.ScenarioContext)

// scenarioDecorator wraps the hooks of a scenario with one concern of the run. It registers
// its Before hooks, lets next register its own, then registers its After hooks: godog runs
// every hook in the order registered, so a decorator's hooks surround next's. godog calls the
// initializer once per scenario, and a suite at a concurrency above 1 calls it from several
// goroutines: what belongs to one scenario lives in s or in the values of one decorate call.
type scenarioDecorator interface {
	decorate(next scenarioHooks) scenarioHooks
}

type scenarioDecoratorFunc func(next scenarioHooks) scenarioHooks

func (f scenarioDecoratorFunc) decorate(next scenarioHooks) scenarioHooks { return f(next) }

// chain applies decorators around initializer, the first outermost.
func chain(initializer service.ScenarioInitializer, decorators ...scenarioDecorator) service.ScenarioInitializer {
	hooks := scenarioHooks(func(_ *scenarioRun, dir service.FeatureDir, report service.ActivityReporter, sc *godog.ScenarioContext) {
		initializer(dir, report, sc)
	})
	for _, d := range slices.Backward(decorators) {
		hooks = d.decorate(hooks)
	}
	return func(dir service.FeatureDir, report service.ActivityReporter, sc *godog.ScenarioContext) {
		hooks(&scenarioRun{}, dir, report, sc)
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

// timeoutDecorator bounds the scenario by timeout, zero meaning none. Its After hook is
// registered before next's, so the deadline is released and the ctx cut from the run's
// cancellation before them: a scenario that ran out of time or was interrupted still cleans
// up. The deadline's cause tells its own timeout from a deadline of the run's ctx.
type timeoutDecorator struct{ timeout time.Duration }

func (d *timeoutDecorator) decorate(next scenarioHooks) scenarioHooks {
	return func(s *scenarioRun, dir service.FeatureDir, report service.ActivityReporter, sc *godog.ScenarioContext) {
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
			ranOut := bounded != nil && errors.Is(context.Cause(bounded), errScenarioTimedOut)
			release()
			ctx = context.WithoutCancel(ctx)
			if ranOut {
				ctx = context.WithValue(ctx, scenarioTimedOut{}, true)
			}
			return ctx, nil
		})
		next(s, dir, report, sc)
	}
}
