package execution

import (
	"path/filepath"
	"slices"
	"testing"

	messages "github.com/cucumber/messages/go/v34"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/raitonbl/sauron/cli/internal/service"
)

// TestScenarioResultCollector has the collector consume a run's events and checks the
// result it gives: the finished scenarios, by feature file in the features' order, each in
// the order written.
func TestScenarioResultCollector(t *testing.T) {
	a := newFeature(t, "a.feature", "Feature: a\n  Scenario: one\n    Given a\n  Scenario: two\n    Given b\n  Scenario: three\n    Given c\n")
	b := newFeature(t, "b.feature", "Feature: b\n  Scenario: four\n    Given d\n")
	finished := func(f service.Feature, i int, outcome service.Outcome) service.Event {
		return service.ScenarioFinishedEvent{Result: service.ScenarioResult{Scenario: service.Scenario{Source: f.Source, Pickle: f.Pickles[i]}, Outcome: outcome}}
	}
	tests := []struct {
		name     string
		features []service.Feature
		events   []service.Event
		want     []wantFeature
	}{
		{
			name:     "in the order written, whatever the order finished",
			features: []service.Feature{a, b},
			events: []service.Event{
				finished(b, 0, service.OutcomePassed),
				finished(a, 2, service.OutcomeSkipped),
				finished(a, 0, service.OutcomeFailed),
				finished(a, 1, service.OutcomePassed),
			},
			want: []wantFeature{
				{source: service.Source{Path: "a.feature"}, scenarios: []string{"one", "two", "three"}, outcomes: []service.Outcome{service.OutcomeFailed, service.OutcomePassed, service.OutcomeSkipped}},
				{source: service.Source{Path: "b.feature"}, scenarios: []string{"four"}, outcomes: []service.Outcome{service.OutcomePassed}},
			},
		},
		{
			name:     "only ScenarioFinishedEvent counts",
			features: []service.Feature{a},
			events: []service.Event{
				service.RunStartedEvent{Scenarios: []service.PlannedScenario{{Scenario: service.Scenario{Source: a.Source, Pickle: a.Pickles[0]}}}},
				service.ScenarioStartedEvent{Scenario: service.Scenario{Source: a.Source, Pickle: a.Pickles[0]}},
				service.StepFinishedEvent{Scenario: service.Scenario{Source: a.Source, Pickle: a.Pickles[0]}, Status: service.StepStatusPassed},
				finished(a, 0, service.OutcomePassed),
				service.RunFinishedEvent{},
			},
			want: []wantFeature{
				{source: service.Source{Path: "a.feature"}, scenarios: []string{"one"}, outcomes: []service.Outcome{service.OutcomePassed}},
			},
		},
		{
			name:     "a feature file with no finished scenario has no result",
			features: []service.Feature{a, b},
			events:   []service.Event{finished(b, 0, service.OutcomePassed)},
			want: []wantFeature{
				{source: service.Source{Path: "b.feature"}, scenarios: []string{"four"}, outcomes: []service.Outcome{service.OutcomePassed}},
			},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Arrange
			collector := newScenarioResultCollector(plannedScenariosOf(tt.features))

			// Act
			collector.consume(envelopesOf(tt.events...))

			// Assert
			got := collector.result()
			require.NotNil(t, got)
			assert.Equal(t, tt.want, featuresOfFiles(got.Results))
		})
	}
}

// TestScenarioResultCollectorPlannedIDs checks that a result carries the planned scenario's id,
// not the id of the pickle godog parsed again.
func TestScenarioResultCollectorPlannedIDs(t *testing.T) {
	feature := newFeature(t, "a.feature", "Feature: a\n  Scenario: one\n    Given a\n")
	planned := service.Scenario{Source: feature.Source, Pickle: feature.Pickles[0]}
	reparsed := func(location *messages.Location) service.Scenario {
		pickle := *feature.Pickles[0]
		pickle.Id = "1"
		pickle.Location = location
		return service.Scenario{Source: feature.Source, Pickle: &pickle}
	}
	tests := []struct {
		name     string
		finished service.Scenario
		wantID   string
	}{
		{name: "a re-parsed scenario gets the planned id", finished: reparsed(feature.Pickles[0].Location), wantID: planned.Id},
		{name: "a scenario that is not planned keeps its own id", finished: reparsed(&messages.Location{Line: 99}), wantID: "1"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Arrange
			collector := newScenarioResultCollector([]service.PlannedScenario{{Scenario: planned}})

			// Act
			collector.consume(envelopesOf(service.ScenarioFinishedEvent{Result: service.ScenarioResult{Scenario: tt.finished, Outcome: service.OutcomePassed}}))

			// Assert
			got := collector.result()
			require.Len(t, got.Results, 1)
			assert.Equal(t, tt.wantID, got.Results[0].Scenario.Id)
		})
	}
}

func TestScenarioResultCollectorPlanned(t *testing.T) {
	// Arrange
	deploy := godogFeature(t, "deploy.feature", reportDeployFeature)
	smoke := godogFeature(t, "smoke.feature", reportSmokeFeature)
	collector := newScenarioResultCollector(plannedScenariosOf([]service.Feature{deploy, smoke}))
	type planned struct {
		name, group string
		steps       int
		keywords    []string
	}

	// Act
	got := collector.result().Planned

	// Assert
	described := make([]planned, 0, len(got))
	for _, p := range got {
		described = append(described, planned{name: p.Scenario.Name, group: p.Group, steps: len(p.Scenario.Steps), keywords: p.Keywords})
	}
	assert.Equal(t, []planned{
		{name: "Deploys on tag", group: "db", steps: 6, keywords: []string{"Given", "*", "And", "When", "Then", "But"}},
		{name: "Answers on /health", steps: 2, keywords: []string{"Given", "Then"}},
		{name: "Has no steps", keywords: []string{}},
	}, described, "every scenario, by feature file, in the order written, with its group and its steps' keywords")
}

// featuresOfFiles is featuresOf for results whose files are named by their base name.
func featuresOfFiles(results []service.ScenarioResult) []wantFeature {
	named := slices.Clone(results)
	for i := range named {
		named[i].Scenario.Source.Path = filepath.Base(named[i].Scenario.Source.Path)
	}
	return featuresOf("", named)
}
