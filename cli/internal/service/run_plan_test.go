package service

import (
	"testing"

	messages "github.com/cucumber/messages/go/v34"
	"github.com/stretchr/testify/assert"
)

func TestScenarioStepText(t *testing.T) {
	steps := SourcedPickle{Pickle: &messages.Pickle{Steps: []*messages.PickleStep{{Text: "a tag is pushed"}, {Text: "it deploys"}}}}
	tests := []struct {
		name    string
		planned Scenario
		index   int
		want    string
	}{
		{name: "with its keyword as written", planned: Scenario{Pickle: steps, StepKeywords: []string{"Given", "And"}}, index: 1, want: "And it deploys"},
		{name: "without a keyword", planned: Scenario{Pickle: steps, StepKeywords: []string{"Given", ""}}, index: 1, want: "it deploys"},
		{name: "fewer keywords than steps", planned: Scenario{Pickle: steps}, index: 0, want: "a tag is pushed"},
		{name: "past its last step", planned: Scenario{Pickle: steps}, index: 2, want: ""},
		{name: "before its first step", planned: Scenario{Pickle: steps}, index: -1, want: ""},
		{name: "no pickle", planned: Scenario{}, index: 0, want: ""},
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
