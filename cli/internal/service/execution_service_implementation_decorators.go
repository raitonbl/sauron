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

// decorate wraps initializer in decorators, the first outermost.
func decorate(initializer integration.Initializer, decorators ...scenarioDecorator) integration.Initializer {
	for _, decorator := range slices.Backward(decorators) {
		initializer = decorator(initializer)
	}
	return initializer
}

// recording records the scenario's result once every other hook has run, from the
// error godog accumulated: the scenario's and every hook's.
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

// skipping skips the scenario when ctx, the run's, is cancelled before it starts. next
// is not called, so a skipped scenario opens no log and binds no step.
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

// logging writes the scenario's log: it opens it before next's hooks, logs each step
// before next's step hooks and its status after them, and closes it once next's After
// hooks have run.
func (r *run) logging(next integration.Initializer) integration.Initializer {
	return func(f integration.Feature, sc *godog.ScenarioContext) {
		var log io.WriteCloser = nopCloser{io.Discard}
		opened := false
		sc.Before(func(ctx context.Context, p *godog.Scenario) (context.Context, error) {
			opening, err := r.logs.Open(r.scenario(p))
			if err != nil {
				return ctx, fmt.Errorf("%w: %w", errSetup, err)
			}
			log, opened = opening, true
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
			if !opened {
				return ctx, nil
			}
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

// writeLog writes to a scenario's log.
func writeLog(log io.Writer, format string, args ...any) error {
	if _, err := fmt.Fprintf(log, format, args...); err != nil {
		return fmt.Errorf("%w: write log: %w", errSetup, err)
	}
	return nil
}
