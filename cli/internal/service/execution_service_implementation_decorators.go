package service

import (
	"context"
	"fmt"
	"io"
	"slices"
	"time"

	"github.com/cucumber/godog"

	"github.com/delfimarime/sauron/cli/internal/integration"
)

// scenarioDecorator wraps the initializer of a scenario with one concern of the run. It
// registers its Before hooks, lets next register its own, then registers its After
// hooks: godog runs every hook in the order registered, so a decorator's hooks surround
// next's. godog calls the initializer once per scenario, so what a decorator keeps in
// its closure is the scenario's; a suite at a concurrency above 1 calls it from several
// goroutines.
type scenarioDecorator func(next integration.Initializer) integration.Initializer

func decorate(initializer integration.Initializer, decorators ...scenarioDecorator) integration.Initializer {
	for _, decorator := range slices.Backward(decorators) {
		initializer = decorator(initializer)
	}
	return initializer
}

func (r *run) recording(next integration.Initializer) integration.Initializer {
	return func(dir integration.FeatureDir, sc *godog.ScenarioContext) {
		var undefined string
		next(dir, sc)
		sc.StepContext().After(func(ctx context.Context, st *godog.Step, status godog.StepResultStatus, _ error) (context.Context, error) {
			if status == godog.StepUndefined && undefined == "" {
				undefined = st.Text
			}
			return ctx, nil
		})
		sc.After(func(ctx context.Context, p *godog.Scenario, err error) (context.Context, error) {
			r.record(r.scenario(p), undefined, err)
			return ctx, nil
		})
	}
}

// skipping does not call next, so a skipped scenario opens no log and binds no step.
func skipping(ctx context.Context) scenarioDecorator {
	return func(next integration.Initializer) integration.Initializer {
		return func(dir integration.FeatureDir, sc *godog.ScenarioContext) {
			if err := ctx.Err(); err != nil {
				sc.Before(func(ctx context.Context, _ *godog.Scenario) (context.Context, error) {
					return ctx, fmt.Errorf("%w: %w", errSkipped, err)
				})
				return
			}
			next(dir, sc)
		}
	}
}

// waitedOut marks the ctx of a scenario whose run was cancelled while it waited for a slot.
type waitedOut struct{}

// slot holds one of slots from the scenario's first Before hook until its last After
// hook, the integration's cleanup included, has run. Registered before deadline, the wait
// does not count against the scenario's timeout. A scenario whose run is cancelled while
// it waits is skipped and gives back nothing: no step runs and logging opens no log, but
// the hooks registered after slot (the integration's folder, plugin hooks and cleanup) still
// run, the Before ones with the run's ctx already cancelled. godog runs every Before hook
// once one fails, and gating them was judged too wide for a Ctrl-C path.
func slot(s slots) scenarioDecorator {
	return func(next integration.Initializer) integration.Initializer {
		return func(dir integration.FeatureDir, sc *godog.ScenarioContext) {
			held := false
			sc.Before(func(ctx context.Context, _ *godog.Scenario) (context.Context, error) {
				if err := s.AcquirePermit(ctx); err != nil {
					return context.WithValue(ctx, waitedOut{}, true), fmt.Errorf("%w: %w", errSkipped, err)
				}
				held = true
				return ctx, nil
			})
			next(dir, sc)
			sc.After(func(ctx context.Context, _ *godog.Scenario, _ error) (context.Context, error) {
				if held {
					s.ReleasePermit()
				}
				return ctx, nil
			})
		}
	}
}

func (r *run) logging(next integration.Initializer) integration.Initializer {
	return func(dir integration.FeatureDir, sc *godog.ScenarioContext) {
		var log io.WriteCloser = nopCloser{io.Discard}
		sc.Before(func(ctx context.Context, p *godog.Scenario) (context.Context, error) {
			if ctx.Value(waitedOut{}) != nil {
				return ctx, nil
			}
			opening, err := r.logs.Open(r.scenario(p))
			if err != nil {
				return ctx, fmt.Errorf("%w: %w", errSetup, err)
			}
			log = opening
			return ctx, nil
		})
		sc.StepContext().Before(func(ctx context.Context, st *godog.Step) (context.Context, error) {
			return ctx, writeLog(log, "step: %s\n", st.Text)
		})
		next(dir, sc)
		sc.StepContext().After(func(ctx context.Context, _ *godog.Step, status godog.StepResultStatus, _ error) (context.Context, error) {
			return ctx, writeLog(log, "  %s\n", status)
		})
		sc.After(func(ctx context.Context, _ *godog.Scenario, _ error) (context.Context, error) {
			if err := log.Close(); err != nil {
				return ctx, fmt.Errorf("%w: close log: %w", errSetup, err)
			}
			return ctx, nil
		})
	}
}

// deadline bounds the scenario by timeout, zero meaning none. Its After hook is
// registered before next's, so the deadline is released and the ctx cut from the run's
// cancellation before them: a scenario that ran out of time or was interrupted still
// cleans up.
func deadline(timeout time.Duration) scenarioDecorator {
	return func(next integration.Initializer) integration.Initializer {
		return func(dir integration.FeatureDir, sc *godog.ScenarioContext) {
			release := context.CancelFunc(func() {})
			sc.Before(func(ctx context.Context, _ *godog.Scenario) (context.Context, error) {
				if timeout > 0 {
					ctx, release = context.WithTimeout(ctx, timeout)
				}
				return ctx, nil
			})
			sc.After(func(ctx context.Context, _ *godog.Scenario, _ error) (context.Context, error) {
				release()
				return context.WithoutCancel(ctx), nil
			})
			next(dir, sc)
		}
	}
}

func writeLog(log io.Writer, format string, args ...any) error {
	if _, err := fmt.Fprintf(log, format, args...); err != nil {
		return fmt.Errorf("%w: write log: %w", errSetup, err)
	}
	return nil
}
