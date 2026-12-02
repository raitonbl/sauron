package runner

import (
	"context"
	"path/filepath"
	"testing"

	"github.com/cucumber/godog"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"

	"github.com/raitonbl/sauron/cli/internal/execution/model"
	"github.com/raitonbl/sauron/cli/internal/execution/service"
	"github.com/raitonbl/sauron/cli/internal/execution/service/runner/report"
)

// Stands for the decorators that name the scenario and start its span.
func tracedAs(sources featureSources, traceID string) scenarioDecorator {
	return scenarioDecoratorFunc(func(next scenarioHookRegistrar) scenarioHookRegistrar {
		return func(s *scenarioHookState, dir service.FeatureWorkDirFunc, report service.ActivityReporter, sc *godog.ScenarioContext) {
			sc.Before(func(ctx context.Context, p *godog.Scenario) (context.Context, error) {
				s.pickle, s.sourcedPickle, s.traceID = p, sources.sourcedPickle(p), traceID
				return ctx, nil
			})
			next(s, dir, report, sc)
		}
	})
}

func TestTelemetryFiles(t *testing.T) {
	tests := []struct {
		name string
		// Drives f; scenario runs the deploy scenario on godog, in the trace traceID.
		act     func(f *telemetryFiles, scenario func(traceID string))
		setup   func(router *MockBasedTraceFileRouter, root string)
		wantErr error
	}{
		{
			name: "openRun opens the run's files at the root",
			act:  func(f *telemetryFiles, _ func(string)) { f.openRun() },
			setup: func(router *MockBasedTraceFileRouter, root string) {
				router.On("Open", "", root).Return(nil).Once()
			},
		},
		{
			name: "a scenario's files open in its folder and close",
			act:  func(_ *telemetryFiles, scenario func(string)) { scenario(reportTraceID) },
			setup: func(router *MockBasedTraceFileRouter, root string) {
				mock.InOrder(
					router.On("Open", reportTraceID, filepath.Join(root, "deploy", "Deploys-on-tag")).Return(nil).Once(),
					router.On("Close", reportTraceID).Return(nil).Once(),
				)
			},
		},
		{
			name:  "no trace id: nothing opened, nothing closed",
			act:   func(_ *telemetryFiles, scenario func(string)) { scenario("") },
			setup: func(*MockBasedTraceFileRouter, string) {},
		},
		{
			name: "the run's files cannot be opened",
			act:  func(f *telemetryFiles, _ func(string)) { f.openRun() },
			setup: func(router *MockBasedTraceFileRouter, root string) {
				router.On("Open", "", root).Return(errOpen).Once()
			},
			wantErr: errOpen,
		},
		{
			name: "a scenario's files cannot be opened",
			act:  func(_ *telemetryFiles, scenario func(string)) { scenario(reportTraceID) },
			setup: func(router *MockBasedTraceFileRouter, _ string) {
				router.On("Open", reportTraceID, mock.Anything).Return(errOpen).Once()
				router.On("Close", reportTraceID).Return(nil).Once()
			},
			wantErr: errOpen,
		},
		{
			name: "a scenario's files cannot be closed",
			act:  func(_ *telemetryFiles, scenario func(string)) { scenario(reportTraceID) },
			setup: func(router *MockBasedTraceFileRouter, _ string) {
				router.On("Open", reportTraceID, mock.Anything).Return(nil).Once()
				router.On("Close", reportTraceID).Return(errOpen).Once()
			},
			wantErr: errOpen,
		},
		{
			name: "the first error is kept",
			act: func(f *telemetryFiles, scenario func(string)) {
				f.openRun()
				scenario(reportTraceID)
			},
			setup: func(router *MockBasedTraceFileRouter, root string) {
				router.On("Open", "", root).Return(errOpen).Once()
				router.On("Open", reportTraceID, mock.Anything).Return(nil).Once()
				router.On("Close", reportTraceID).Return(errBoom).Once()
			},
			wantErr: errOpen,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Arrange
			features := []model.FeatureFile{godogFeature(t, "deploy.feature", reportDeployFeature)}
			root := t.TempDir()
			router := &MockBasedTraceFileRouter{}
			router.Test(t)
			tt.setup(router, root)
			f := newTelemetryFiles(router, nil, root, plannedScenariosOf(features))
			in, err := newGodogSuiteInput(suiteOf(t, features...))
			require.NoError(t, err)
			scenario := func(traceID string) {
				noHooks := func(service.FeatureWorkDirFunc, service.ActivityReporter, *godog.ScenarioContext) {}
				runChained(t, t.Context(), in, (&godogSuiteRunner{}).decorateInitializer(noHooks, f.closeDecorator(), tracedAs(in.sources, traceID), f.openDecorator()))
			}

			// Act
			tt.act(f, scenario)

			// Assert
			router.AssertExpectations(t)
			if tt.wantErr != nil {
				require.ErrorIs(t, f.err(), tt.wantErr)
				assert.ErrorContains(t, f.err(), "runner: report: ")
				assert.NotErrorIs(t, f.err(), errBoom)
				return
			}
			require.NoError(t, f.err())
		})
	}
}

func TestTelemetryFilesPublishTheScenarioProgress(t *testing.T) {
	// Arrange
	features := []model.FeatureFile{godogFeature(t, "deploy.feature", reportDeployFeature)}
	router := &MockBasedTraceFileRouter{}
	router.On("Open", reportTraceID, mock.Anything).Return(nil).Once()
	router.On("Close", reportTraceID).Return(nil).Once()
	var published []model.Event
	f := newTelemetryFiles(router, func(e model.Event) { published = append(published, e) }, t.TempDir(), plannedScenariosOf(features))
	in, err := newGodogSuiteInput(suiteOf(t, features...))
	require.NoError(t, err)
	noHooks := func(service.FeatureWorkDirFunc, service.ActivityReporter, *godog.ScenarioContext) {}
	runChained(t, t.Context(), in, (&godogSuiteRunner{}).decorateInitializer(noHooks, f.closeDecorator(), tracedAs(in.sources, reportTraceID), f.openDecorator()))

	// Act
	router.progress[reportTraceID]("Waiting for gitlab: no workflow found yet", 3)

	// Assert
	require.Len(t, published, 1)
	progressed, ok := published[0].(model.StepProgressedEvent)
	require.True(t, ok)
	assert.Equal(t, model.StepProgress{Message: "Waiting for gitlab: no workflow found yet", Attempt: 3}, progressed.Progress)
	assert.Equal(t, "Deploys on tag", progressed.Scenario.Name)
}

func TestTelemetryFilesDirectories(t *testing.T) {
	// Arrange
	features := []model.FeatureFile{
		newFeature(t, "deploy.feature", "Feature: Deploy\n  Scenario: Deploys on tag\n    Given a\n  Scenario: Rolls back\n    Given a\n"),
		newFeature(t, "rows.feature", "Feature: Rows\n  Scenario Outline: Row\n    Given <v>\n    Examples:\n      | v |\n      | a |\n      | b |\n"),
	}
	planned := plannedScenariosOf(features)
	root := t.TempDir()
	want := map[string]string{}
	dirs := report.NewScenarioDirectories(root, planned)
	for _, p := range planned {
		want[p.Pickle.Location()] = dirs.Of(p.Pickle)
	}

	// Act
	f := newTelemetryFiles(&MockBasedTraceFileRouter{}, nil, root, planned)

	// Assert
	require.Len(t, want, 4)
	assert.Contains(t, want, features[1].Source.Path+":7")
	assert.Equal(t, filepath.Join(root, "rows", "Row[2]"), want[features[1].Source.Path+":7"])
	assert.Equal(t, want, f.directoryByLocation)
}
