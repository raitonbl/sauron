package integration

import (
	"context"
	"errors"
	"fmt"
	"maps"
	"os"
	"slices"
	"strings"
	"sync"

	"github.com/cucumber/godog"
	"go.uber.org/zap"

	"github.com/raitonbl/sauron/plugin-sdk/step"

	"github.com/raitonbl/sauron/cli/internal/app/config"
	"github.com/raitonbl/sauron/cli/internal/execution/integration/builtin"
	"github.com/raitonbl/sauron/cli/internal/execution/integration/runtime"
	"github.com/raitonbl/sauron/cli/internal/execution/integration/service/lifecycle"
	"github.com/raitonbl/sauron/cli/internal/execution/integration/service/workspace"
	"github.com/raitonbl/sauron/cli/internal/execution/model"
	"github.com/raitonbl/sauron/cli/internal/execution/service"
)

func newScenarioInitializer(
	logger *zap.Logger, catalog SentenceCatalog, driver builtin.DriverFactory,
	toolkitFactory builtin.ToolkitFactory, rc runtime.RunContext, cfg config.Configuration,
) service.ScenarioInitializer {
	return func(dir service.FeatureWorkDirFunc, report service.ActivityReporter, sc *godog.ScenarioContext) {
		state := runtime.NewState()
		// Registered first, so the scenario has its folder before any other hook runs.
		sc.Before(makeScenarioDir(dir, state))
		sc.Before(renderCommitMessage(cfg.Repository.CommitMessage, state))
		scenarioRC := rc
		scenarioRC.Parameters = map[string]string{}
		sc.Before(fillScenarioParameters(rc, scenarioRC.Parameters))
		b := runtime.NewBinder(
			runtime.NewResolver(state, scenarioRC),
			append(tableDecoders(), runtime.WithStepScope(state.Open, state.Seal))...,
		)
		d := driver(state)
		ws := workspace.New(state, workspaceOptions(cfg.HTTP.Download))
		tk := toolkitFactory(ws, state, state, d)
		err := catalog.Bind(sc, b, ScenarioScope{Driver: d, Tools: tk, State: state})
		reportEngineActivity(sc, state, report)
		opts := lifecycle.UndoOptions{MergeRequests: cfg.Execution.PostExecutionCleanup.Enabled}
		sc.After(cleanup(func(ctx context.Context) error { return d.Cleanup(ctx, opts) }))
		sc.After(cleanup(tk.Cleanup))
		if err != nil {
			err = fmt.Errorf("integration: %w", err)
			logger.Error("the scenario could not be bound", zap.Error(err))
			sc.Before(func(ctx context.Context, _ *godog.Scenario) (context.Context, error) { return ctx, err })
		}
		// Registered last, so the folder goes once everything else cleaned up.
		sc.After(removeScenarioDir(state))
	}
}

func workspaceOptions(d config.Download) workspace.Options {
	return workspace.Options{Retry: d.Retry, MaxSize: int64(d.MaxSize)}
}

func makeScenarioDir(featureDir service.FeatureWorkDirFunc, state *runtime.State) godog.BeforeScenarioHook {
	return func(ctx context.Context, p *godog.Scenario) (context.Context, error) {
		parent, err := featureDir(p.Uri)
		if err != nil {
			return ctx, fmt.Errorf("integration: scenario dir: %w", err)
		}
		dir, err := os.MkdirTemp(parent, "scenario-*")
		if err != nil {
			return ctx, fmt.Errorf("integration: scenario dir: %w", err)
		}
		state.SetDir(dir)
		return ctx, nil
	}
}

// The scenario's preset is known only once it starts: the resolver was built with parameters, which this fills
// before any step reads it.
func fillScenarioParameters(rc runtime.RunContext, parameters map[string]string) godog.BeforeScenarioHook {
	return func(ctx context.Context, p *godog.Scenario) (context.Context, error) {
		maps.Copy(parameters, rc.ParametersOf(service.PresetAmong(p, rc.PresetParameters)))
		return ctx, nil
	}
}

// Rendered once the scenario's identity is known; the configuration's check makes a failure unlikely, and a failure
// fails the scenario before it pushes a commit with no message.
func renderCommitMessage(template string, state *runtime.State) godog.BeforeScenarioHook {
	return func(ctx context.Context, _ *godog.Scenario) (context.Context, error) {
		id := model.ScenarioIdentityOf(ctx)
		message, err := runtime.CommitMessage(template, runtime.CommitMessageData{
			ExecutionName: id.ExecutionName, ExecutionID: id.ExecutionID,
			Project: id.Project, Feature: id.Feature, Scenario: id.Scenario,
		})
		if err != nil {
			return ctx, fmt.Errorf("integration: commit message: %w", err)
		}
		if strings.TrimSpace(message) == "" {
			return ctx, errors.New("integration: commit message: renders empty")
		}
		state.SetCommitMessage(message)
		return ctx, nil
	}
}

// Reports on every change, so a run's URL shows while the step that found it still waits on it.
// Every run seen so far is sent, as the State keeps only the last.
func reportEngineActivity(sc *godog.ScenarioContext, state *runtime.State, report service.ActivityReporter) {
	var (
		mu       sync.Mutex
		scenario *godog.Scenario
		reported step.GitRef
		runs     []model.WorkflowRun
	)
	sc.Before(func(ctx context.Context, p *godog.Scenario) (context.Context, error) {
		mu.Lock()
		defer mu.Unlock()
		scenario = p
		return ctx, nil
	})
	state.OnActivityChange(func() {
		mu.Lock()
		defer mu.Unlock()
		ref, _ := state.GitRef()
		added := false
		if w, ok := state.Workflow(); ok && !slices.ContainsFunc(runs, func(r model.WorkflowRun) bool { return r.ID == w.ID }) {
			runs, added = append(runs, model.WorkflowRun{ID: w.ID, URL: w.URL}), true
		}
		if ref == reported && !added {
			return
		}
		reported = ref
		message, url := state.Commit(ref.SHA)
		message, _, _ = strings.Cut(message, "\n")
		report(scenario, model.EngineActivity{
			Branch:          ref.Branch,
			Commit:          ref.SHA,
			CommitMessage:   message,
			CommitURL:       url,
			MergeRequestID:  ref.MergeRequest.ID,
			MergeRequestURL: ref.MergeRequest.URL,
			GitEvent:        string(ref.Event),
			GitEventAt:      ref.At,
			Workflows:       slices.Clone(runs),
		})
	})
}

func removeScenarioDir(state *runtime.State) godog.AfterScenarioHook {
	return func(ctx context.Context, _ *godog.Scenario, _ error) (context.Context, error) {
		dir := state.Dir()
		if dir == "" {
			return ctx, nil
		}
		if err := os.RemoveAll(dir); err != nil {
			return ctx, fmt.Errorf("integration: remove scenario dir: %w", err)
		}
		return ctx, nil
	}
}

// undo runs on a ctx cut from the scenario's cancellation, so a scenario that ran out of time or
// was interrupted still cleans up.
func cleanup(undo func(context.Context) error) godog.AfterScenarioHook {
	return func(ctx context.Context, _ *godog.Scenario, _ error) (context.Context, error) {
		if err := undo(context.WithoutCancel(ctx)); err != nil {
			return ctx, fmt.Errorf("integration: cleanup: %w", err)
		}
		return ctx, nil
	}
}
