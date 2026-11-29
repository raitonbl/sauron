package runner

import (
	"context"
	"fmt"
	"path/filepath"
	"sync"

	"github.com/cucumber/godog"

	"github.com/raitonbl/sauron/cli/internal/service"
)

// traceFileRouter opens a trace's telemetry files in a folder, the run's own under the
// trace id "", and closes them.
type traceFileRouter interface {
	Open(traceID, dir string) error
	Close(traceID string) error
}

// telemetryFiles opens the run's telemetry files at the report's root, which telemetry closes
// once it stops, and each scenario's in its folder while its span is open. A scenario with no
// trace id has none. A file that cannot be opened or closed fails the run, never a scenario:
// the first error is kept for err.
type telemetryFiles struct {
	traceFiles traceFileRouter
	root       string
	// directory is each planned scenario's folder under root, by Location.
	directory map[string]string
	mu        sync.Mutex
	first     error
}

func newTelemetryFiles(traceFiles traceFileRouter, root string, planned []service.PlannedScenario) *telemetryFiles {
	directory := make(map[string]string, len(planned))
	for _, p := range planned {
		directory[p.Scenario.Location()] = filepath.Join(root, filepath.FromSlash(p.Directory))
	}
	return &telemetryFiles{traceFiles: traceFiles, root: root, directory: directory}
}

func (f *telemetryFiles) openRun() {
	f.keep(f.traceFiles.Open("", f.root))
}

// openDecorator opens the scenario's files in its Before hook: registered inside the span decorator,
// so the trace id is known, and outside the scenario's start, so they are open before
// ScenarioStartedEvent.
func (f *telemetryFiles) openDecorator() scenarioDecorator {
	return scenarioDecoratorFunc(func(next scenarioHooks) scenarioHooks {
		return func(s *scenarioHookState, dir service.FeatureDir, report service.ActivityReporter, sc *godog.ScenarioContext) {
			sc.Before(func(ctx context.Context, _ *godog.Scenario) (context.Context, error) {
				if s.traceID != "" {
					f.keep(f.traceFiles.Open(s.traceID, f.directory[s.scenario.Location()]))
				}
				return ctx, nil
			})
			next(s, dir, report, sc)
		}
	})
}

// closeDecorator closes the scenario's files in its After hook: registered outside the span decorator,
// so the span has ended, and what it exported is in them.
func (f *telemetryFiles) closeDecorator() scenarioDecorator {
	return scenarioDecoratorFunc(func(next scenarioHooks) scenarioHooks {
		return func(s *scenarioHookState, dir service.FeatureDir, report service.ActivityReporter, sc *godog.ScenarioContext) {
			next(s, dir, report, sc)
			sc.After(func(ctx context.Context, _ *godog.Scenario, _ error) (context.Context, error) {
				if s.traceID != "" {
					f.keep(f.traceFiles.Close(s.traceID))
				}
				return ctx, nil
			})
		}
	})
}

func (f *telemetryFiles) keep(err error) {
	if err == nil {
		return
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.first == nil {
		f.first = err
	}
}

// err is the first error of an open or a close.
func (f *telemetryFiles) err() error {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.first == nil {
		return nil
	}
	return fmt.Errorf("execution: report: %w", f.first)
}
