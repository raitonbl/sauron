package execution

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/cucumber/godog"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.uber.org/zap"

	"github.com/delfimarime/sauron/cli/internal/service"
)

func passingAndFailingSteps(_ service.FeatureDir, sc *godog.ScenarioContext) {
	sc.Step(`^passes$`, func() error { return nil })
	sc.Step(`^fails$`, func() error { return errBoom })
}

// TestWithScenarioLogDecorator runs one scenario on the real suite runner, with its log in a
// folder, and checks the log, its steps' statuses and the step it stopped at.
func TestWithScenarioLogDecorator(t *testing.T) {
	tests := []struct {
		name         string
		feature      string
		wantLog      string
		wantStatuses []service.StepStatus
		wantStep     int
		wantErr      error
		wantMsg      string
	}{
		{
			name:         "logs each step and its status",
			feature:      "Feature: f\n  Scenario: s\n    Given passes\n    Then passes\n",
			wantLog:      "step: passes\n  passed\nstep: passes\n  passed\n",
			wantStatuses: []service.StepStatus{service.StepStatusPassed, service.StepStatusPassed},
			wantStep:     2,
		},
		{
			name:         "the log ends at a failed step, and the steps after it are skipped",
			feature:      "Feature: f\n  Scenario: s\n    Given fails\n    Then fails\n    Then passes\n",
			wantLog:      "step: fails\n  failed\n",
			wantStatuses: []service.StepStatus{service.StepStatusFailed, service.StepStatusSkipped, service.StepStatusSkipped},
			wantStep:     1,
			wantErr:      errBoom,
			wantMsg:      "boom",
		},
		{
			name:         "the log ends at an undefined step, and the steps after it are skipped",
			feature:      "Feature: f\n  Scenario: s\n    Given is not defined\n    Then passes\n",
			wantLog:      "step: is not defined\n  undefined\n",
			wantStatuses: []service.StepStatus{service.StepStatusUndefined, service.StepStatusSkipped},
			wantStep:     1,
			wantErr:      service.ErrNotImplemented,
			wantMsg:      `executor: step not implemented: "is not defined"`,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Arrange
			feature := newFeature(t, "f.feature", tt.feature)
			dir := t.TempDir()
			monitor, events := recordEvents()
			s := suiteOf(t, feature)
			s.Logs, s.Monitor = newDirectoryLogs(dir, []service.Feature{feature}), monitor

			// Act
			err := newSuiteRunner(zap.NewNop(), passingAndFailingSteps).Run(t.Context(), s)

			// Assert
			require.NoError(t, err)
			var statuses []service.StepStatus
			for _, e := range events() {
				if finished, ok := e.(service.StepFinished); ok {
					statuses = append(statuses, finished.Status)
				}
			}
			assert.Equal(t, tt.wantStatuses, statuses)
			results := resultsOf(events())
			require.Len(t, results, 1)
			assert.Equal(t, tt.wantStep, results[0].Step)
			log, readErr := os.ReadFile(filepath.Join(dir, "f", "s.log"))
			require.NoError(t, readErr)
			assert.Equal(t, tt.wantLog, string(log))
			if tt.wantErr == nil {
				assert.NoError(t, results[0].Err)
				return
			}
			assert.ErrorIs(t, results[0].Err, tt.wantErr)
			assert.EqualError(t, results[0].Err, tt.wantMsg)
		})
	}
}
