package runner

import (
	"context"
	"fmt"
	"path/filepath"
	"sync"

	"github.com/cucumber/godog"

	"github.com/raitonbl/sauron/cli/internal/execution/model"
	"github.com/raitonbl/sauron/cli/internal/execution/service"
)

// The run's own files are opened under the trace id "".
type traceFileRouter interface {
	Open(traceID, dir string) error
	// Hands traceID's progress lines to report until Close(traceID).
	OnProgress(traceID string, report func(message string, attempt int))
	Close(traceID string) error
}

// Opens the run's telemetry files at the report's root, which telemetry closes once it stops, and each scenario's in
// its folder while its span is open; a scenario with no trace id has none. While a scenario's files are open, its
// progress lines are published as StepProgressedEvent. A file that cannot be opened or closed fails the run, never
// a scenario: the first error is kept for err.
type telemetryFiles struct {
	traceFiles          traceFileRouter
	publish             func(model.Event)
	root                string
	directoryByLocation map[string]string
	mu                  sync.Mutex
	firstErr            error
}

func newTelemetryFiles(traceFiles traceFileRouter, publish func(model.Event), root string, planned []model.Scenario) *telemetryFiles {
	directory := make(map[string]string, len(planned))
	for _, p := range planned {
		directory[p.Pickle.Location()] = filepath.Join(root, filepath.FromSlash(p.Directory))
	}
	return &telemetryFiles{traceFiles: traceFiles, publish: publish, root: root, directoryByLocation: directory}
}

func (f *telemetryFiles) openRun() {
	f.keepFirstError(f.traceFiles.Open("", f.root))
}

// Registered inside the span decorator, so the trace id is known, and outside the scenario's start,
// so the files are open before ScenarioStartedEvent.
func (f *telemetryFiles) openDecorator() scenarioDecorator {
	return scenarioDecoratorFunc(func(next scenarioHookRegistrar) scenarioHookRegistrar {
		return func(s *scenarioHookState, dir service.FeatureWorkDirFunc, report service.ActivityReporter, sc *godog.ScenarioContext) {
			sc.Before(func(ctx context.Context, _ *godog.Scenario) (context.Context, error) {
				if s.traceID != "" {
					f.keepFirstError(f.traceFiles.Open(s.traceID, f.directoryByLocation[s.sourcedPickle.Location()]))
					scenario := s.sourcedPickle
					f.traceFiles.OnProgress(s.traceID, func(message string, attempt int) {
						f.publish(model.StepProgressedEvent{Scenario: scenario, Progress: model.StepProgress{Message: message, Attempt: attempt}})
					})
				}
				return ctx, nil
			})
			next(s, dir, report, sc)
		}
	})
}

// Registered outside the span decorator, so the span has ended and what it exported is in the files.
func (f *telemetryFiles) closeDecorator() scenarioDecorator {
	return scenarioDecoratorFunc(func(next scenarioHookRegistrar) scenarioHookRegistrar {
		return func(s *scenarioHookState, dir service.FeatureWorkDirFunc, report service.ActivityReporter, sc *godog.ScenarioContext) {
			next(s, dir, report, sc)
			sc.After(func(ctx context.Context, _ *godog.Scenario, _ error) (context.Context, error) {
				if s.traceID != "" {
					f.keepFirstError(f.traceFiles.Close(s.traceID))
				}
				return ctx, nil
			})
		}
	})
}

func (f *telemetryFiles) keepFirstError(err error) {
	if err == nil {
		return
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.firstErr == nil {
		f.firstErr = err
	}
}

func (f *telemetryFiles) err() error {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.firstErr == nil {
		return nil
	}
	return fmt.Errorf("runner: report: %w", f.firstErr)
}
