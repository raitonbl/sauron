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
// its closure is the scenario's.
type scenarioDecorator func(next integration.Initializer) integration.Initializer

func decorate(initializer integration.Initializer, decorators ...scenarioDecorator) integration.Initializer {
	for _, decorator := range slices.Backward(decorators) {
		initializer = decorator(initializer)
	}
	return initializer
}

func (r *run) recording(next integration.Initializer) integration.Initializer {
	return func(f integration.Feature, sc *godog.ScenarioContext) {
		var undefined string
		next(f, sc)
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
		return func(f integration.Feature, sc *godog.ScenarioContext) {
			if err := ctx.Err(); err != nil {
				sc.Before(func(ctx context.Context, _ *godog.Scenario) (context.Context, error) {
					return ctx, fmt.Errorf("%w: %w", errSkipped, err)
				})
				return
			}
			next(f, sc)
		}
	}
}

func (r *run) logging(next integration.Initializer) integration.Initializer {
	return func(f integration.Feature, sc *godog.ScenarioContext) {
		var log io.WriteCloser = nopCloser{io.Discard}
		sc.Before(func(ctx context.Context, p *godog.Scenario) (context.Context, error) {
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
		next(f, sc)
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
		return func(f integration.Feature, sc *godog.ScenarioContext) {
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
			next(f, sc)
		}
	}
}

func writeLog(log io.Writer, format string, args ...any) error {
	if _, err := fmt.Fprintf(log, format, args...); err != nil {
		return fmt.Errorf("%w: write log: %w", errSetup, err)
	}
	return nil
}
