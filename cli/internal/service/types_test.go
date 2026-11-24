package service

import (
	"testing"

	messages "github.com/cucumber/messages/go/v34"
	"github.com/stretchr/testify/assert"
)

func TestScenarioLine(t *testing.T) {
	tests := []struct {
		name     string
		scenario Scenario
		want     int64
	}{
		{name: "no pickle", scenario: Scenario{}, want: 0},
		{name: "no location", scenario: Scenario{Pickle: &messages.Pickle{}}, want: 0},
		{name: "its location's line", scenario: Scenario{Pickle: &messages.Pickle{Location: &messages.Location{Line: 7}}}, want: 7},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Act
			got := tt.scenario.Line()

			// Assert
			assert.Equal(t, tt.want, got)
		})
	}
}

func TestScenarioLocation(t *testing.T) {
	tests := []struct {
		name     string
		scenario Scenario
		want     string
	}{
		{name: "no pickle", scenario: Scenario{Source: Source{Path: "a.feature"}}, want: "a.feature:0"},
		{name: "its path and line", scenario: Scenario{Source: Source{Path: "books/b/a.feature"}, Pickle: &messages.Pickle{Location: &messages.Location{Line: 7}}}, want: "books/b/a.feature:7"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Act
			got := tt.scenario.Location()

			// Assert
			assert.Equal(t, tt.want, got)
		})
	}
}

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

func TestFeatureGroupOf(t *testing.T) {
	grouped, ungrouped := &messages.Pickle{Id: "1"}, &messages.Pickle{Id: "2"}
	tests := []struct {
		name    string
		feature Feature
		pickle  *messages.Pickle
		want    string
	}{
		{name: "a grouped pickle", feature: Feature{Groups: map[string]string{"1": "g"}}, pickle: grouped, want: "g"},
		{name: "a pickle in no group", feature: Feature{Groups: map[string]string{"1": "g"}}, pickle: ungrouped, want: ""},
		{name: "a feature with no group", feature: Feature{}, pickle: grouped, want: ""},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Act
			got := tt.feature.GroupOf(tt.pickle)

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

func TestPlannedScenarioStepText(t *testing.T) {
	steps := Scenario{Pickle: &messages.Pickle{Steps: []*messages.PickleStep{{Text: "a tag is pushed"}, {Text: "it deploys"}}}}
	tests := []struct {
		name    string
		planned PlannedScenario
		index   int
		want    string
	}{
		{name: "with its keyword as written", planned: PlannedScenario{Scenario: steps, Keywords: []string{"Given", "And"}}, index: 1, want: "And it deploys"},
		{name: "without a keyword", planned: PlannedScenario{Scenario: steps, Keywords: []string{"Given", ""}}, index: 1, want: "it deploys"},
		{name: "fewer keywords than steps", planned: PlannedScenario{Scenario: steps}, index: 0, want: "a tag is pushed"},
		{name: "past its last step", planned: PlannedScenario{Scenario: steps}, index: 2, want: ""},
		{name: "before its first step", planned: PlannedScenario{Scenario: steps}, index: -1, want: ""},
		{name: "no pickle", planned: PlannedScenario{}, index: 0, want: ""},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Act
			got := tt.planned.StepText(tt.index)

			// Assert
			assert.Equal(t, tt.want, got)
		})
	}
}
