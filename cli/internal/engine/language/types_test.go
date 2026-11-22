package language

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
