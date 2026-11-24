package execution

import (
	"context"
	"sync/atomic"

	"github.com/cucumber/godog"

	"github.com/delfimarime/sauron/cli/internal/service"
)

// concurrencyLimit bounds the scenarios of a run running at once. Its waiters are served
// first come, first served.
type concurrencyLimit interface {
	AcquirePermit(ctx context.Context) error
	ReleasePermit()
}

// permitPolicy is how a suite's scenarios hold the run's permits, and so whether a scenario
// announces its wait.
type permitPolicy interface {
	// holdForSuite blocks until the suite has what it holds for its whole run, or admission ends.
	holdForSuite(admission context.Context) (release func(), err error)
	// scenarioPermitDecorator puts withWaitEvent outside the wait of a scenario that waits.
	scenarioPermitDecorator(withWaitEvent scenarioDecoratorFunc) scenarioDecoratorFunc
}

// permitPerGroup holds one permit from before the group's first scenario until after its
// last, so no other scenario takes it in between.
type permitPerGroup struct{ limit concurrencyLimit }

func (g permitPerGroup) holdForSuite(admission context.Context) (func(), error) {
	if err := g.limit.AcquirePermit(admission); err != nil {
		return nil, err
	}
	return g.limit.ReleasePermit, nil
}

func (permitPerGroup) scenarioPermitDecorator(scenarioDecoratorFunc) scenarioDecoratorFunc {
	return func(next service.ScenarioInitializer) service.ScenarioInitializer { return next }
}

// permitPerScenario has each scenario hold a permit of its own while it runs. It counts the
// ones held, so the suite gives back any whose scenario never reached its last After hook:
// godog does not recover a panic of a hook that ran before it.
type permitPerScenario struct {
	limit concurrencyLimit
	held  atomic.Int64
	// admission is the suite's, which its scenarios wait for a permit within.
	admission context.Context
}

func newPermitPerScenario(limit concurrencyLimit) *permitPerScenario {
	return &permitPerScenario{limit: limit}
}

// AcquirePermit waits within the suite's admission, not ctx: the admission ends with the run's
// ctx, which ctx comes from, and on a drain. A scenario no longer admitted gets no permit, and
// the admission's cause as its error, which withPermitDecorator wraps.
func (s *permitPerScenario) AcquirePermit(context.Context) error {
	// Checked first: the bulkhead picks at random when a permit is free and the admission has ended.
	if cause := context.Cause(s.admission); cause != nil {
		return cause //nolint:wrapcheck // the cause is wrapped by withPermitDecorator
	}
	if err := s.limit.AcquirePermit(s.admission); err != nil {
		return context.Cause(s.admission) //nolint:wrapcheck // the cause is wrapped by withPermitDecorator
	}
	s.held.Add(1)
	return nil
}

func (s *permitPerScenario) ReleasePermit() {
	s.held.Add(-1)
	s.limit.ReleasePermit()
}

// holdForSuite holds nothing for the suite; it keeps admission for its scenarios' waits.
func (s *permitPerScenario) holdForSuite(admission context.Context) (func(), error) {
	s.admission = admission
	return s.releaseHeld, nil
}

func (s *permitPerScenario) releaseHeld() {
	for n := s.held.Load(); n > 0; n = s.held.Load() {
		if s.held.CompareAndSwap(n, n-1) {
			s.limit.ReleasePermit()
		}
	}
}

func (s *permitPerScenario) scenarioPermitDecorator(withWaitEvent scenarioDecoratorFunc) scenarioDecoratorFunc {
	return chainDecorators(withWaitEvent, withPermitDecorator(s))
}

// waitedOut marks the ctx of a scenario that the run stopped admitting while it waited for a
// permit.
type waitedOut struct{}

// withPermitDecorator holds one of limit's permits from the scenario's first Before hook
// until its last After hook, the integration's cleanup included, has run. Registered
// before the timeout, the wait does not count against the scenario's timeout. A scenario
// whose run is cancelled or drained while it waits is skipped and gives back nothing: no
// step runs, no log is opened and no ScenarioStarted is sent, but the hooks registered after
// it (the integration's folder, plugin hooks and cleanup) still run, the Before ones with the
// run's ctx cancelled when the run was. godog runs every Before hook once one fails, and
// gating them was judged too wide for a Ctrl-C path.
func withPermitDecorator(limit concurrencyLimit) scenarioDecoratorFunc {
	return func(next service.ScenarioInitializer) service.ScenarioInitializer {
		return func(dir service.FeatureDir, sc *godog.ScenarioContext) {
			held := false
			sc.Before(func(ctx context.Context, _ *godog.Scenario) (context.Context, error) {
				if err := limit.AcquirePermit(ctx); err != nil {
					return context.WithValue(ctx, waitedOut{}, true), skipped(err)
				}
				held = true
				return ctx, nil
			})
			next(dir, sc)
			sc.After(func(ctx context.Context, _ *godog.Scenario, _ error) (context.Context, error) {
				if held {
					limit.ReleasePermit()
				}
				return ctx, nil
			})
		}
	}
}
