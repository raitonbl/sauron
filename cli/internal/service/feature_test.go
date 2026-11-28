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
		{name: "its path and line", scenario: Scenario{Source: Source{Path: "collections/b/a.feature"}, Pickle: &messages.Pickle{Location: &messages.Location{Line: 7}}}, want: "collections/b/a.feature:7"},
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
