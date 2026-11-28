package execution

import (
	"context"
	"path/filepath"
	"testing"
	"time"

	"github.com/oklog/ulid/v2"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"

	"github.com/delfimarime/sauron/cli/internal/app/config"
	"github.com/delfimarime/sauron/cli/internal/service"
)

// startAndFinish tells the suite's monitor that each of its scenarios started in the trace
// traceID and passed.
func startAndFinish(traceID string) func(mock.Arguments) {
	return func(args mock.Arguments) {
		s := args.Get(1).(suite)
		for _, f := range s.Features {
			for _, p := range f.Pickles {
				scenario := service.Scenario{Source: f.Source, Pickle: p}
				s.Monitor.Notify(service.ScenarioStarted{Scenario: scenario, TraceID: traceID, At: time.Now()})
				s.Monitor.Notify(service.ScenarioFinished{Result: service.ScenarioResult{Scenario: scenario, Outcome: service.OutcomePassed}, At: time.Now()})
			}
		}
	}
}

func TestRunOpensTelemetryFilesOnlyWithAReport(t *testing.T) {
	tests := []struct {
		name string
		// reportDir is the report's folder under the test's folder root, "" for no report.
		reportDir func(root string) string
		setup     func(router *MockBasedTelemetryFileRouter, reportDir string)
	}{
		{name: "no report, no router call", reportDir: func(string) string { return "" }, setup: func(*MockBasedTelemetryFileRouter, string) {}},
		{
			name: "a report opens the run's files and each scenario's", reportDir: func(root string) string { return filepath.Join(root, "out") },
			setup: func(router *MockBasedTelemetryFileRouter, reportDir string) {
				router.On("Open", "", reportDir).Return(nil).Once()
				router.On("Open", reportTraceID, filepath.Join(reportDir, "deploy", "Deploys-on-tag")).Return(nil).Once()
				router.On("Close", reportTraceID).Return(nil).Once()
			},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Arrange
			features := []service.Feature{godogFeature(t, "deploy.feature", reportDeployFeature)}
			reportDir := tt.reportDir(t.TempDir())
			router := &MockBasedTelemetryFileRouter{}
			router.Test(t)
			tt.setup(router, reportDir)
			exec := &MockBasedSuiteRunner{}
			exec.On("Run", mock.Anything, mock.Anything).Run(startAndFinish(reportTraceID)).Return(nil).Once()
			monitor, _ := recordEvents()
			plan := service.ExecutionPlan{ReportDir: reportDir, Monitor: monitor}
			r, err := newRun(planSuites(features), plan, exec, reportBuildInfo, reportConfig(), config.NewSecretMask(reportConfig()), router)
			require.NoError(t, err)

			// Act
			err = r.start(t.Context())

			// Assert
			require.NoError(t, err)
			require.NoError(t, r.close())
			exec.AssertExpectations(t)
			router.AssertExpectations(t)
		})
	}
}

// runEvents starts a run of features with plan, whose suites run is called for, and gives
// the events its monitor was told of.
func runEvents(t *testing.T, ctx context.Context, features []service.Feature, plan service.ExecutionPlan, run func(mock.Arguments)) []service.Event {
	t.Helper()
	exec := &MockBasedSuiteRunner{}
	exec.On("Run", mock.Anything, mock.Anything).Run(run).Return(nil).Maybe()
	monitor, events := recordEvents()
	plan.Monitor = monitor
	r, err := newRun(planSuites(features), plan, exec, reportBuildInfo, reportConfig(), config.NewSecretMask(reportConfig()), &MockBasedTelemetryFileRouter{})
	require.NoError(t, err)
	_ = r.start(ctx)
	require.NoError(t, r.close())
	return events()
}

func runStartedOf(t *testing.T, events []service.Event) service.RunStarted {
	t.Helper()
	require.NotEmpty(t, events)
	started, ok := events[0].(service.RunStarted)
	require.True(t, ok, "the first event is RunStarted")
	return started
}

func TestRunStartedCarriesThePlan(t *testing.T) {
	const release = "01JDZ8K3V7Q2M4N6P8R0S2T4V6"
	tests := []struct {
		name     string
		plan     service.ExecutionPlan
		wantID   string
		wantName string
	}{
		{name: "no id: the run makes a ULID", plan: service.ExecutionPlan{Path: "collections/smoke"}},
		{
			name: "the plan's id and name", plan: service.ExecutionPlan{ID: release, Name: "Release check", Path: "collections/smoke"},
			wantID: release, wantName: "Release check",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Arrange
			deploy := newFeature(t, "deploy.feature", "Feature: Deploy\n  Ships the build.\n\n  Scenario: Deploys on tag\n    Given a tag\n    Then it ships\n")
			smoke := newFeature(t, "smoke.feature", "Feature: Smoke\n\n  Scenario: Answers\n    Given it is up\n")
			wantPath, err := filepath.Abs(tt.plan.Path)
			require.NoError(t, err)

			// Act
			events := runEvents(t, t.Context(), []service.Feature{deploy, smoke}, tt.plan, func(mock.Arguments) {})

			// Assert
			got := runStartedOf(t, events)
			if tt.wantID == "" {
				_, err := ulid.ParseStrict(got.RunID)
				assert.NoError(t, err, "the run id is a ULID")
			} else {
				assert.Equal(t, tt.wantID, got.RunID)
			}
			assert.Equal(t, tt.wantName, got.Name)
			assert.True(t, filepath.IsAbs(got.Path))
			assert.Equal(t, wantPath, got.Path)
			assert.Equal(t, []service.PlannedFeature{
				{ID: deploy.ID, Name: "Deploy", Description: "Ships the build.", Source: deploy.Source},
				{ID: smoke.ID, Name: "Smoke", Source: smoke.Source},
			}, got.Features)
			require.Len(t, got.Scenarios, 2)
			assert.Equal(t, deploy.ID, got.Scenarios[0].FeatureID)
			assert.Equal(t, deploy.Pickles[0].Id, got.Scenarios[0].Scenario.Id)
			assert.Equal(t, []int64{5, 6}, got.Scenarios[0].Lines)
			assert.Equal(t, "deploy/Deploys-on-tag", got.Scenarios[0].Directory)
			assert.Equal(t, smoke.ID, got.Scenarios[1].FeatureID)
			assert.Equal(t, smoke.Pickles[0].Id, got.Scenarios[1].Scenario.Id)
			assert.Equal(t, []int64{4}, got.Scenarios[1].Lines)
			assert.Equal(t, "smoke/Answers", got.Scenarios[1].Directory)
		})
	}
}

// runAnnouncements keeps the RunDraining, RunCancelling and RunFinished of events, by type
// name, in the order sent.
func runAnnouncements(events []service.Event) []string {
	var got []string
	for _, e := range events {
		switch e.(type) {
		case service.RunDraining:
			got = append(got, "RunDraining")
		case service.RunCancelling:
			got = append(got, "RunCancelling")
		case service.RunFinished:
			got = append(got, "RunFinished")
		}
	}
	return got
}

func TestRunAnnouncesCancel(t *testing.T) {
	tests := []struct {
		name string
		// before runs before the run starts, during inside its suite.
		before, during func(cancel, closeDrain func())
		want           []string
	}{
		{
			name: "cancel while running", before: func(func(), func()) {},
			during: func(cancel, _ func()) { cancel() },
			want:   []string{"RunCancelling", "RunFinished"},
		},
		{
			name: "drain then cancel", before: func(func(), func()) {},
			during: func(cancel, closeDrain func()) { closeDrain(); cancel() },
			want:   []string{"RunDraining", "RunCancelling", "RunFinished"},
		},
		{
			name: "finished without a cancel", before: func(func(), func()) {}, during: func(func(), func()) {},
			want: []string{"RunFinished"},
		},
		{
			name: "drain closed before the start, then cancel", before: func(cancel, closeDrain func()) { closeDrain(); cancel() },
			during: func(func(), func()) {},
			want:   []string{"RunDraining", "RunCancelling", "RunFinished"},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Arrange
			features := []service.Feature{newFeature(t, "smoke.feature", "Feature: Smoke\n\n  Scenario: Answers\n    Given it is up\n")}
			ctx, cancel := context.WithCancel(t.Context())
			defer cancel()
			drain := make(chan struct{})
			closeDrain := func() { close(drain) }
			tt.before(cancel, closeDrain)

			// Act
			events := runEvents(t, ctx, features, service.ExecutionPlan{Drain: drain}, func(mock.Arguments) { tt.during(cancel, closeDrain) })

			// Assert
			assert.Equal(t, tt.want, runAnnouncements(events))
			assert.IsType(t, service.RunFinished{}, events[len(events)-1], "no event follows RunFinished")
		})
	}
}
