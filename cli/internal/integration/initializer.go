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
	"github.com/delfimarime/sauron/cli/internal/service"
)

func newInitializer(
	logger *zap.Logger, catalog Catalog, driver builtin.DriverFactory,
	toolkitFactory builtin.ToolkitFactory, rc runtime.RunContext, cfg config.Configuration,
) service.ScenarioInitializer {
	return func(dir service.FeatureDir, sc *godog.ScenarioContext) {
		shared := runtime.NewState()
		// Registered first, so the scenario has its folder before any other hook runs.
		sc.Before(makeDir(dir, shared))
		b := runtime.NewBinder(
			runtime.NewResolver(shared, rc),
			append(decoders(), runtime.WithStepScope(shared.Open, shared.Seal))...,
		)
		d := driver(shared)
		ws := workspace.New(shared, downloads(cfg.HTTP.Download))
		tk := toolkitFactory(ws, shared, shared, d)
		err := catalog.Bind(sc, b, Scope{Driver: d, Tools: tk, Shared: shared})
		opts := lifecycle.UndoOptions{MergeRequests: cfg.Execution.PostExecutionCleanup.Enabled}
		sc.After(cleanup(func(ctx context.Context) error { return d.Cleanup(ctx, opts) }))
		sc.After(cleanup(tk.Cleanup))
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
	return workspace.Options{Retry: d.Retry, MaxSize: int64(d.MaxSize)}
}

func makeDir(featureDir service.FeatureDir, shared *runtime.State) godog.BeforeScenarioHook {
	return func(ctx context.Context, p *godog.Scenario) (context.Context, error) {
		parent, err := featureDir(p.Uri)
		if err != nil {
			return ctx, fmt.Errorf("integration: scenario dir: %w", err)
		}
		dir, err := os.MkdirTemp(parent, "scenario-*")
		if err != nil {
			return ctx, fmt.Errorf("integration: scenario dir: %w", err)
		}
		shared.WithDir(dir)
		return ctx, nil
	}
}

// Runs whatever the scenario's outcome.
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

// Undoes the driver's branches and unfinished runs (the merge requests as
// post_execution_cleanup says) and the toolkit's containers, passed or not. Its ctx is
// cut from the scenario's cancellation, so a scenario that ran out of time or was
// interrupted still cleans up.
func cleanup(undo func(context.Context) error) godog.AfterScenarioHook {
	return func(ctx context.Context, _ *godog.Scenario, _ error) (context.Context, error) {
		if err := undo(context.WithoutCancel(ctx)); err != nil {
			return ctx, fmt.Errorf("integration: cleanup: %w", err)
		}
		return ctx, nil
	}
}
