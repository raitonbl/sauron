package integration

import (
	"context"
	"fmt"
	"os"

	"github.com/cucumber/godog"
	"go.uber.org/zap"

	"github.com/delfimarime/sauron/cli/internal/app/config"
	"github.com/delfimarime/sauron/cli/internal/integration/builtin"
	"github.com/delfimarime/sauron/cli/internal/integration/runtime"
	"github.com/delfimarime/sauron/cli/internal/integration/service/lifecycle"
	"github.com/delfimarime/sauron/cli/internal/integration/service/workspace"
)

func newInitializer(
	logger *zap.Logger, catalog Catalog,
	driver builtin.DriverFactory, tools builtin.ToolkitFactory,
	rc runtime.RunContext, cfg config.Configuration,
) Initializer {
	return func(f Feature, sc *godog.ScenarioContext) {
		shared := runtime.NewState()
		// Registered first, so the scenario has its folder before any other hook runs.
		sc.Before(makeDir(f, shared))
		b := runtime.NewBinder(
			runtime.NewResolver(shared, rc),
			append(decoders(), runtime.WithStepScope(shared.Open, shared.Seal))...,
		)
		d, err := driver(shared)
		if err == nil {
			ws := workspace.New(shared, downloads(cfg.HTTP.Download))
			tk := tools(ws, shared, shared, d)
			err = catalog.Bind(sc, b, Scope{Driver: d, Tools: tk, Shared: shared})
			opts := lifecycle.UndoOptions{MergeRequests: cfg.Execution.PostExecutionCleanup.Enabled}
			sc.After(cleanup(func(ctx context.Context) error { return d.Cleanup(ctx, opts) }))
			sc.After(cleanup(tk.Cleanup))
		}
		if err != nil {
			err = fmt.Errorf("integration: %w", err)
			logger.Error("the scenario could not be bound", zap.Error(err))
			sc.Before(func(ctx context.Context, _ *godog.Scenario) (context.Context, error) { return ctx, err })
		}
		// Registered last, so the folder goes once everything else cleaned up.
		sc.After(removeDir(shared))
	}
}

func downloads(d config.Download) workspace.Options {
	return workspace.Options{MaxAttempts: d.MaxAttempts, Backoff: d.Backoff, MaxSize: int64(d.MaxSize)}
}

// makeDir makes the scenario's folder in its feature's folder and gives it to shared.
func makeDir(f Feature, shared *runtime.State) godog.BeforeScenarioHook {
	return func(ctx context.Context, _ *godog.Scenario) (context.Context, error) {
		dir, err := os.MkdirTemp(f.Dir, "scenario-*")
		if err != nil {
			return ctx, fmt.Errorf("integration: scenario dir: %w", err)
		}
		shared.WithDir(dir)
		return ctx, nil
	}
}

// removeDir removes the scenario's folder and every file in it, whatever the scenario's
// outcome.
func removeDir(shared *runtime.State) godog.AfterScenarioHook {
	return func(ctx context.Context, _ *godog.Scenario, _ error) (context.Context, error) {
		dir := shared.Dir()
		if dir == "" {
			return ctx, nil
		}
		if err := os.RemoveAll(dir); err != nil {
			return ctx, fmt.Errorf("integration: remove scenario dir: %w", err)
		}
		return ctx, nil
	}
}

// cleanup undoes what the scenario created once it has run, passed or not: the driver's
// branches and unfinished runs (the merge requests as post_execution_cleanup says), the
// toolkit's containers. Its ctx is cut from the scenario's cancellation, so a scenario
// that ran out of time or was interrupted still cleans up.
func cleanup(undo func(context.Context) error) godog.AfterScenarioHook {
	return func(ctx context.Context, _ *godog.Scenario, _ error) (context.Context, error) {
		if err := undo(context.WithoutCancel(ctx)); err != nil {
			return ctx, fmt.Errorf("integration: cleanup: %w", err)
		}
		return ctx, nil
	}
}
