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

func TestResultPassed(t *testing.T) {
	ok := FeatureResult{Scenarios: []ScenarioResult{{Outcome: OutcomePassed}}}
	failed := FeatureResult{Scenarios: []ScenarioResult{{Outcome: OutcomePassed}, {Outcome: OutcomeErrored}}}
	tests := []struct {
		name   string
		result *ExecutionResult
		want   bool
	}{
		{name: "no feature file", result: &ExecutionResult{}, want: true},
		{name: "every feature file passed", result: &ExecutionResult{Features: []FeatureResult{{}, ok}}, want: true},
		{name: "one failed scenario fails its feature file and the result", result: &ExecutionResult{Features: []FeatureResult{ok, failed}}, want: false},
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

func TestOutcomeString(t *testing.T) {
	tests := []struct {
		outcome Outcome
		want    string
	}{
		{outcome: OutcomePassed, want: "passed"},
		{outcome: OutcomeFailed, want: "failed"},
		{outcome: OutcomeErrored, want: "errored"},
		{outcome: OutcomeSkipped, want: "skipped"},
		{outcome: Outcome(0), want: "unknown"},
	}
	for _, tt := range tests {
		t.Run(tt.want, func(t *testing.T) {
			// Act
			got := tt.outcome.String()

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
