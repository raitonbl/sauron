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
			err = catalog.Bind(sc, b, Scope{Driver: d, Tools: tools(ws, shared, shared, d), Shared: shared})
			sc.After(cleanup(d, lifecycle.UndoOptions{MergeRequests: cfg.Execution.PostExecutionCleanup.Enabled}))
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

// cleanup undoes what the scenario created once it has run, passed or not: always the
// branches and the unfinished runs, the merge requests as opts says. Its ctx is cut from
// the scenario's cancellation, so a scenario that ran out of time or was interrupted
// still cleans up.
func cleanup(d builtin.Driver, opts lifecycle.UndoOptions) godog.AfterScenarioHook {
	return func(ctx context.Context, _ *godog.Scenario, _ error) (context.Context, error) {
		if err := d.Cleanup(context.WithoutCancel(ctx), opts); err != nil {
			return ctx, fmt.Errorf("integration: cleanup: %w", err)
		}
		return ctx, nil
	}
}
