package execution

import (
	"path/filepath"
	"slices"
	"sync"
	"sync/atomic"
	"testing"
	"testing/synctest"
	"time"

	messages "github.com/cucumber/messages/go/v34"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/raitonbl/sauron/cli/internal/service"
)

// raiseTo sets most to n when n is greater, from any goroutine.
func raiseTo(most *atomic.Int64, n int64) {
	for m := most.Load(); n > m && !most.CompareAndSwap(m, n); m = most.Load() {
	}
}

// TestWithSerializedDeliveryDecorator notifies from several goroutines at once a monitor that
// takes a second over each event: it never holds two at a time, and gets every one but those
// it panics over, which give the turn back.
func TestWithSerializedDeliveryDecorator(t *testing.T) {
	tests := []struct {
		name          string
		senders       int
		panics        int64
		wantDelivered int64
	}{
		{name: "two scenarios at once", senders: 2, wantDelivered: 2},
		{name: "many scenarios at once", senders: 16, wantDelivered: 16},
		{name: "a monitor that panics does not block the next event", senders: 3, panics: 1, wantDelivered: 2},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				// Arrange
				var active, most, delivered, panics atomic.Int64
				panics.Store(tt.panics)
				slow := service.MonitorFunc(func(service.Event) {
					if panics.Add(-1) >= 0 {
						panic("monitor failed")
					}
					raiseTo(&most, active.Add(1))
					time.Sleep(time.Second)
					active.Add(-1)
					delivered.Add(1)
				})
				monitor := withSerializedDeliveryDecorator(slow)
				var wg sync.WaitGroup

				// Act
				for i := range tt.senders {
					wg.Go(func() {
						defer func() { _ = recover() }()
						monitor.Notify(service.StepStartedEvent{Index: i})
					})
				}
				wg.Wait()

				// Assert
				assert.Equal(t, int64(1), most.Load(), "one event at a time")
				assert.Equal(t, tt.wantDelivered, delivered.Load())
			})
		})
	}
}

func TestBroadcastMonitor(t *testing.T) {
	events := []service.Event{
		service.RunStartedEvent{RunID: "r"},
		service.ScenarioStartedEvent{TraceID: "t"},
		service.StepStartedEvent{Index: 1},
		service.RunFinishedEvent{Err: errBoom},
	}
	first, gotFirst := recordEvents()
	second, gotSecond := recordEvents()
	afterNil, gotAfterNil := recordEvents()
	tests := []struct {
		name     string
		monitors []service.Monitor
		received []func() []service.Event
	}{
		{
			name:     "every monitor gets every event, in order",
			monitors: []service.Monitor{first, second},
			received: []func() []service.Event{gotFirst, gotSecond},
		},
		{
			name:     "a nil monitor is skipped",
			monitors: []service.Monitor{nil, afterNil, nil},
			received: []func() []service.Event{gotAfterNil},
		},
		{
			name: "no monitor",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Arrange
			monitor := broadcastMonitor(tt.monitors...)

			// Act
			for _, e := range events {
				monitor.Notify(e)
			}

			// Assert
			for _, got := range tt.received {
				assert.Equal(t, events, got())
			}
		})
	}
}

// TestScenarioResultCollector notifies the collector of a run's events and checks the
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
			for _, e := range tt.events {
				collector.Notify(e)
			}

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
			collector.Notify(service.ScenarioFinishedEvent{Result: service.ScenarioResult{Scenario: tt.finished, Outcome: service.OutcomePassed}})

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
