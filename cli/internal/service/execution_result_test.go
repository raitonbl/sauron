package service

import (
	"testing"

	messages "github.com/cucumber/messages/go/v34"
	"github.com/stretchr/testify/assert"
)

func TestResultPassed(t *testing.T) {
	tests := []struct {
		name   string
		result *ExecutionResult
		want   bool
	}{
		{name: "no scenario", result: &ExecutionResult{}, want: true},
		{name: "every scenario passed", result: &ExecutionResult{Results: []ScenarioResult{{Outcome: OutcomePassed}, {Outcome: OutcomePassed}}}, want: true},
		{name: "one failed scenario fails the result", result: &ExecutionResult{Results: []ScenarioResult{{Outcome: OutcomePassed}, {Outcome: OutcomeErrored}}}, want: false},
		{name: "one skipped scenario fails the result", result: &ExecutionResult{Results: []ScenarioResult{{Outcome: OutcomeSkipped}}}, want: false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Act
			got := tt.result.Passed()

			// Assert
			assert.Equal(t, tt.want, got)
		})
	}
}

func TestScenarioResultSetupAndCleanupFailed(t *testing.T) {
	twoSteps := Scenario{Pickle: &messages.Pickle{Steps: []*messages.PickleStep{{Text: "a"}, {Text: "b"}}}}
	tests := []struct {
		name        string
		result      ScenarioResult
		wantSetup   bool
		wantCleanup bool
	}{
		{name: "errored before any step ran, started or not", result: ScenarioResult{Scenario: twoSteps, Outcome: OutcomeErrored}, wantSetup: true},
		{name: "failed before any step ran", result: ScenarioResult{Scenario: twoSteps, Outcome: OutcomeFailed}, wantSetup: true},
		{name: "skipped before any step ran is no failure", result: ScenarioResult{Scenario: twoSteps, Outcome: OutcomeSkipped}},
		{name: "a failed step", result: ScenarioResult{Scenario: twoSteps, Outcome: OutcomeFailed, Step: 2, StepStatus: StepStatusFailed}},
		{
			name:        "failed after the last step passed",
			result:      ScenarioResult{Scenario: twoSteps, Outcome: OutcomeFailed, Step: 2, StepStatus: StepStatusPassed},
			wantCleanup: true,
		},
		{
			name:        "errored after the last step passed",
			result:      ScenarioResult{Scenario: twoSteps, Outcome: OutcomeErrored, Step: 2, StepStatus: StepStatusPassed},
			wantCleanup: true,
		},
		{name: "failed after a step before the last passed", result: ScenarioResult{Scenario: twoSteps, Outcome: OutcomeFailed, Step: 1, StepStatus: StepStatusPassed}},
		{name: "passed after its last step", result: ScenarioResult{Scenario: twoSteps, Outcome: OutcomePassed, Step: 2, StepStatus: StepStatusPassed}},
		{name: "no pickle to count its steps", result: ScenarioResult{Outcome: OutcomeFailed, Step: 2, StepStatus: StepStatusPassed}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Act
			setup, cleanup := tt.result.SetupFailed(), tt.result.CleanupFailed()

			// Assert
			assert.Equal(t, tt.wantSetup, setup, "setup")
			assert.Equal(t, tt.wantCleanup, cleanup, "cleanup")
		})
	}
}
