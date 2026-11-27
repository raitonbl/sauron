package execution

import (
	"path/filepath"
	"testing"
	"time"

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
			features := []service.Feature{reportFeature(t, "deploy.feature", reportDeployFeature)}
			reportDir := tt.reportDir(t.TempDir())
			router := &MockBasedTelemetryFileRouter{}
			router.Test(t)
			tt.setup(router, reportDir)
			exec := &MockBasedSuiteRunner{}
			exec.On("Run", mock.Anything, mock.Anything).Run(startAndFinish(reportTraceID)).Return(nil).Once()
			monitor, _ := recordEvents()
			plan := service.ExecutionPlan{ReportDir: reportDir, Monitor: monitor}
			r, err := newRun(planSuites(features), plan, exec, reportBuild, reportConfig(), config.NewSecretMask(reportConfig()), router)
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
