package runner

import (
	"testing"

	"github.com/cucumber/godog"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.uber.org/zap"

	"github.com/raitonbl/sauron/cli/internal/service"
)

func passingAndFailingSteps(_ service.FeatureDir, _ service.ActivityReporter, sc *godog.ScenarioContext) {
	sc.Step(`^passes$`, func() error { return nil })
	sc.Step(`^fails$`, func() error { return errBoom })
	sc.Step(`^is pending$`, func() error { return godog.ErrPending })
}

// TestStepEventPublisherStepStatuses runs one scenario on the real suite runner
// and checks its steps' statuses and the step it stopped at.
func TestStepEventPublisherStepStatuses(t *testing.T) {
	tests := []struct {
		name         string
		feature      string
		wantStatuses []service.StepStatus
		wantStep     int
		wantErr      error
		wantMsg      string
		// wantStepErr and wantStepMsg are the error of the first step's StepFinishedEvent.
		wantStepErr error
		wantStepMsg string
	}{
		{
			name:         "every step passed",
			feature:      "Feature: f\n  Scenario: s\n    Given passes\n    Then passes\n",
			wantStatuses: []service.StepStatus{service.StepStatusPassed, service.StepStatusPassed},
			wantStep:     2,
		},
		{
			name:         "the steps after a failed step are skipped",
			feature:      "Feature: f\n  Scenario: s\n    Given fails\n    Then fails\n    Then passes\n",
			wantStatuses: []service.StepStatus{service.StepStatusFailed, service.StepStatusSkipped, service.StepStatusSkipped},
			wantStep:     1,
			wantErr:      errBoom,
			wantMsg:      "boom",
		},
		{
			name:         "the steps after an undefined step are skipped",
			feature:      "Feature: f\n  Scenario: s\n    Given is not defined\n    Then passes\n",
			wantStatuses: []service.StepStatus{service.StepStatusErrored, service.StepStatusSkipped},
			wantStep:     1,
			wantErr:      service.ErrNotImplemented,
			wantMsg:      `executor: step not implemented: "is not defined"`,
			wantStepErr:  service.ErrNotImplemented,
			wantStepMsg:  `executor: step not implemented: "is not defined"`,
		},
		{
			name:         "an undefined step is errored, its error naming its text",
			feature:      "Feature: f\n  Scenario: s\n    Given the project \"group/x\"\n",
			wantStatuses: []service.StepStatus{service.StepStatusErrored},
			wantStep:     1,
			wantErr:      service.ErrNotImplemented,
			wantMsg:      `executor: step not implemented: "the project \"group/x\""`,
			wantStepErr:  service.ErrNotImplemented,
			wantStepMsg:  `executor: step not implemented: "the project \"group/x\""`,
		},
		{
			name:         "a pending step is errored with godog's error",
			feature:      "Feature: f\n  Scenario: s\n    Given is pending\n    Then passes\n",
			wantStatuses: []service.StepStatus{service.StepStatusErrored, service.StepStatusSkipped},
			wantStep:     1,
			wantErr:      godog.ErrPending,
			wantMsg:      "step implementation is pending",
			wantStepErr:  godog.ErrPending,
			wantStepMsg:  "step implementation is pending",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Arrange
			feature := newFeature(t, "f.feature", tt.feature)
			publish, events := recordEvents()
			s := suiteOn(t, publish, feature)

			// Act
			err := newGodogSuiteRunner(zap.NewNop(), noopTracer, passingAndFailingSteps).Run(t.Context(), s)

			// Assert
			require.NoError(t, err)
			finished := stepsFinishedIn(events(), "s")
			statuses := make([]service.StepStatus, 0, len(finished))
			for _, f := range finished {
				statuses = append(statuses, f.Status)
			}
			assert.Equal(t, tt.wantStatuses, statuses)
			if tt.wantStepErr != nil {
				assert.ErrorIs(t, finished[0].Err, tt.wantStepErr)
				assert.EqualError(t, finished[0].Err, tt.wantStepMsg)
			}
			results := resultsOf(events())
			require.Len(t, results, 1)
			assert.Equal(t, tt.wantStep, results[0].Step)
			if tt.wantErr == nil {
				assert.NoError(t, results[0].Err)
				return
			}
			assert.ErrorIs(t, results[0].Err, tt.wantErr)
			assert.EqualError(t, results[0].Err, tt.wantMsg)
		})
	}
}

func stepsFinishedIn(events []service.Event, scenario string) []service.StepFinishedEvent {
	var finished []service.StepFinishedEvent
	for _, e := range events {
		if f, ok := e.(service.StepFinishedEvent); ok && f.Scenario.Name == scenario {
			finished = append(finished, f)
		}
	}
	return finished
}
