package execution

import (
	"context"
	"fmt"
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

// permitPolicy is how a suite's scenarios hold the run's permits.
type permitPolicy interface {
	// holdForSuite blocks until the suite has what it holds for its whole run, or ctx ends.
	holdForSuite(ctx context.Context) (release func(), err error)
	scenarioPermitDecorator() scenarioDecoratorFunc
}

// permitPerGroup holds one permit from before the group's first scenario until after its
// last, so no other scenario takes it in between.
type permitPerGroup struct{ limit concurrencyLimit }

func (g permitPerGroup) holdForSuite(ctx context.Context) (func(), error) {
	if err := g.limit.AcquirePermit(ctx); err != nil {
		return nil, err
	}
	return g.limit.ReleasePermit, nil
}

func (permitPerGroup) scenarioPermitDecorator() scenarioDecoratorFunc {
	return func(next service.ScenarioInitializer) service.ScenarioInitializer { return next }
}

// permitPerScenario has each scenario hold a permit of its own while it runs. It counts the
// ones held, so the suite gives back any whose scenario never reached its last After hook:
// godog does not recover a panic of a hook that ran before it.
type permitPerScenario struct {
	limit concurrencyLimit
	held  atomic.Int64
}

func newPermitPerScenario(limit concurrencyLimit) *permitPerScenario {
	return &permitPerScenario{limit: limit}
}

func (s *permitPerScenario) AcquirePermit(ctx context.Context) error {
	if err := s.limit.AcquirePermit(ctx); err != nil {
		return err
	}
	s.held.Add(1)
	return nil
}

func (s *permitPerScenario) ReleasePermit() {
	s.held.Add(-1)
	s.limit.ReleasePermit()
}

func (s *permitPerScenario) holdForSuite(context.Context) (func(), error) {
	return s.releaseHeld, nil
}

func (s *permitPerScenario) releaseHeld() {
	for n := s.held.Load(); n > 0; n = s.held.Load() {
		if s.held.CompareAndSwap(n, n-1) {
			s.limit.ReleasePermit()
		}
	}
}

func (s *permitPerScenario) scenarioPermitDecorator() scenarioDecoratorFunc {
	return withPermitDecorator(s)
}

// waitedOut marks the ctx of a scenario whose run was cancelled while it waited for a permit.
type waitedOut struct{}

// withPermitDecorator holds one of limit's permits from the scenario's first Before hook
// until its last After hook, the integration's cleanup included, has run. Registered
// before the timeout, the wait does not count against the scenario's timeout. A scenario
// whose run is cancelled while it waits is skipped and gives back nothing: no step runs and
// logging opens no log, but the hooks registered after it (the integration's folder, plugin
// hooks and cleanup) still run, the Before ones with the run's ctx already cancelled. godog
// runs every Before hook once one fails, and gating them was judged too wide for a Ctrl-C path.
func withPermitDecorator(limit concurrencyLimit) scenarioDecoratorFunc {
	return func(next service.ScenarioInitializer) service.ScenarioInitializer {
		return func(dir service.FeatureDir, sc *godog.ScenarioContext) {
			held := false
			sc.Before(func(ctx context.Context, _ *godog.Scenario) (context.Context, error) {
				if err := limit.AcquirePermit(ctx); err != nil {
					return context.WithValue(ctx, waitedOut{}, true), fmt.Errorf("%w: %w", errSkipped, err)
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
