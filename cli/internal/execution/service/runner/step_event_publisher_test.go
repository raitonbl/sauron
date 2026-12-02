package runner

import (
	"testing"

	"github.com/cucumber/godog"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.uber.org/zap"

	"github.com/raitonbl/sauron/cli/internal/execution/model"
	"github.com/raitonbl/sauron/cli/internal/execution/service"
)

func passingAndFailingSteps(_ service.FeatureWorkDirFunc, _ service.ActivityReporter, sc *godog.ScenarioContext) {
	sc.Step(`^passes$`, func() error { return nil })
	sc.Step(`^fails$`, func() error { return errBoom })
	sc.Step(`^is pending$`, func() error { return godog.ErrPending })
}

func TestStepEventPublisherStepStatuses(t *testing.T) {
	tests := []struct {
		name         string
		feature      string
		wantStatuses []model.StepStatus
		wantStep     int
		wantErr      error
		wantMsg      string
		// With wantStepMsg, the error of the first step's StepFinishedEvent.
		wantStepErr error
		wantStepMsg string
	}{
		{
			name:         "every step passed",
			feature:      "Feature: f\n  Scenario: s\n    Given passes\n    Then passes\n",
			wantStatuses: []model.StepStatus{model.StepStatusPassed, model.StepStatusPassed},
			wantStep:     2,
		},
		{
			name:         "the steps after a failed step are skipped",
			feature:      "Feature: f\n  Scenario: s\n    Given fails\n    Then fails\n    Then passes\n",
			wantStatuses: []model.StepStatus{model.StepStatusFailed, model.StepStatusSkipped, model.StepStatusSkipped},
			wantStep:     1,
			wantErr:      errBoom,
			wantMsg:      "boom",
		},
		{
			name:         "the steps after an undefined step are skipped",
			feature:      "Feature: f\n  Scenario: s\n    Given is not defined\n    Then passes\n",
			wantStatuses: []model.StepStatus{model.StepStatusErrored, model.StepStatusSkipped},
			wantStep:     1,
			wantErr:      errNotImplemented,
			wantMsg:      `runner: step not implemented: "is not defined"`,
			wantStepErr:  errNotImplemented,
			wantStepMsg:  `runner: step not implemented: "is not defined"`,
		},
		{
			name:         "an undefined step is errored, its error naming its text",
			feature:      "Feature: f\n  Scenario: s\n    Given the project \"group/x\"\n",
			wantStatuses: []model.StepStatus{model.StepStatusErrored},
			wantStep:     1,
			wantErr:      errNotImplemented,
			wantMsg:      `runner: step not implemented: "the project \"group/x\""`,
			wantStepErr:  errNotImplemented,
			wantStepMsg:  `runner: step not implemented: "the project \"group/x\""`,
		},
		{
			name:         "a pending step is errored with godog's error",
			feature:      "Feature: f\n  Scenario: s\n    Given is pending\n    Then passes\n",
			wantStatuses: []model.StepStatus{model.StepStatusErrored, model.StepStatusSkipped},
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
			statuses := make([]model.StepStatus, 0, len(finished))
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
			assert.Equal(t, tt.wantStep, results[0].LastStepNumber)
			if tt.wantErr == nil {
				assert.NoError(t, results[0].Err)
				return
			}
			assert.ErrorIs(t, results[0].Err, tt.wantErr)
			assert.EqualError(t, results[0].Err, tt.wantMsg)
		})
	}
}

func stepsFinishedIn(events []model.Event, scenario string) []model.StepFinishedEvent {
	var finished []model.StepFinishedEvent
	for _, e := range events {
		if f, ok := e.(model.StepFinishedEvent); ok && f.Scenario.Name == scenario {
			finished = append(finished, f)
		}
	}
	return finished
}
