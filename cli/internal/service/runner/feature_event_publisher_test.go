package runner

import (
	"fmt"
	"slices"
	"sync"
	"testing"
	"testing/synctest"
	"time"

	messages "github.com/cucumber/messages/go/v34"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/raitonbl/sauron/cli/internal/service"
)

var featurePublisherStart = time.Date(2026, 11, 24, 10, 0, 0, 0, time.UTC)

// scenarioIn is the scenario at line of the feature file whose path is its feature's id.
func scenarioIn(feature string, line int64) service.Scenario {
	return service.Scenario{
		Source: service.Source{Path: feature},
		Pickle: &messages.Pickle{Location: &messages.Location{Line: line}},
	}
}

// plannedIn plans count scenarios of feature, at lines 1 to count.
func plannedIn(feature string, count int64) []service.PlannedScenario {
	planned := make([]service.PlannedScenario, 0, count)
	for line := int64(1); line <= count; line++ {
		planned = append(planned, service.PlannedScenario{Scenario: scenarioIn(feature, line), FeatureID: feature})
	}
	return planned
}

func startedIn(feature string, line int64, at time.Time) service.ScenarioStartedEvent {
	return service.ScenarioStartedEvent{Scenario: scenarioIn(feature, line), At: at}
}

func finishedIn(feature string, line int64, at time.Time) service.ScenarioFinishedEvent {
	return service.ScenarioFinishedEvent{
		Result: service.ScenarioResult{Scenario: scenarioIn(feature, line), Outcome: service.OutcomePassed},
		At:     at,
	}
}

// featureTrace is events as "FS a", "S a/1", "F a/1" and "FF a".
func featureTrace(events []service.Event) []string {
	trace := make([]string, 0, len(events))
	for _, e := range events {
		switch e := e.(type) {
		case service.FeatureStartedEvent:
			trace = append(trace, "FS "+e.FeatureID)
		case service.FeatureFinishedEvent:
			trace = append(trace, "FF "+e.FeatureID)
		case service.ScenarioStartedEvent:
			trace = append(trace, fmt.Sprintf("S %s/%d", e.Scenario.Source.Path, e.Scenario.Line()))
		case service.ScenarioFinishedEvent:
			trace = append(trace, fmt.Sprintf("F %s/%d", e.Result.Scenario.Source.Path, e.Result.Scenario.Line()))
		default:
			trace = append(trace, fmt.Sprintf("%T", e))
		}
	}
	return trace
}

func TestFeatureEventPublisher(t *testing.T) {
	at := featurePublisherStart
	tests := []struct {
		name string
		act  func(l *featureEventPublisher)
		want []string
	}{
		{
			name: "first start opens the feature, last finish closes it",
			act: func(l *featureEventPublisher) {
				l.scenarioStarted(startedIn("a", 1, at))
				l.scenarioStarted(startedIn("a", 2, at))
				l.scenarioFinished(finishedIn("a", 1, at))
				l.scenarioFinished(finishedIn("a", 2, at))
			},
			want: []string{"FS a", "S a/1", "S a/2", "F a/1", "F a/2", "FF a"},
		},
		{
			name: "features are apart",
			act: func(l *featureEventPublisher) {
				l.scenarioStarted(startedIn("a", 1, at))
				l.scenarioStarted(startedIn("b", 1, at))
				l.scenarioFinished(finishedIn("b", 1, at))
			},
			want: []string{"FS a", "S a/1", "FS b", "S b/1", "F b/1", "FF b"},
		},
		{
			name: "a feature none of whose scenarios starts still finishes",
			act: func(l *featureEventPublisher) {
				l.scenarioFinished(finishedIn("a", 1, at))
				l.scenarioFinished(finishedIn("a", 2, at))
			},
			want: []string{"F a/1", "F a/2", "FF a"},
		},
		{
			name: "a started and a never-started scenario",
			act: func(l *featureEventPublisher) {
				l.scenarioStarted(startedIn("a", 1, at))
				l.scenarioFinished(finishedIn("a", 2, at))
				l.scenarioFinished(finishedIn("a", 1, at))
			},
			want: []string{"FS a", "S a/1", "F a/2", "F a/1", "FF a"},
		},
		{
			name: "an unplanned scenario is published alone",
			act: func(l *featureEventPublisher) {
				l.scenarioStarted(startedIn("x", 1, at))
				l.scenarioFinished(finishedIn("x", 1, at))
			},
			want: []string{"S x/1", "F x/1"},
		},
		{
			name: "fewer finishes than planned: no FeatureFinishedEvent",
			act: func(l *featureEventPublisher) {
				l.scenarioStarted(startedIn("a", 1, at))
				l.scenarioFinished(finishedIn("a", 1, at))
			},
			want: []string{"FS a", "S a/1", "F a/1"},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Arrange
			publish, events := recordEvents()
			l := newFeatureEventPublisher(publish, slices.Concat(plannedIn("a", 2), plannedIn("b", 1)))

			// Act
			tt.act(l)

			// Assert
			assert.Equal(t, tt.want, featureTrace(events()))
		})
	}
}

func TestFeatureEventPublisherDates(t *testing.T) {
	// Arrange
	at := featurePublisherStart
	planned := slices.Concat(plannedIn("a", 2), plannedIn("b", 1))
	publish, events := recordEvents()
	l := newFeatureEventPublisher(publish, planned)
	state := &service.RunState{}
	state.Apply(service.RunStartedEvent{
		RunID: "r", At: at,
		Features:  []service.PlannedFeature{{ID: "a"}, {ID: "b"}},
		Scenarios: planned,
	})

	// Act
	l.scenarioStarted(startedIn("a", 1, at.Add(1*time.Second)))
	l.scenarioStarted(startedIn("a", 2, at.Add(2*time.Second)))
	l.scenarioFinished(finishedIn("a", 2, at.Add(3*time.Second)))
	l.scenarioFinished(finishedIn("b", 1, at.Add(4*time.Second)))
	l.scenarioFinished(finishedIn("a", 1, at.Add(5*time.Second)))

	// Assert
	featureStarted := map[string]service.FeatureStartedEvent{}
	featureFinished := map[string]service.FeatureFinishedEvent{}
	for _, e := range events() {
		state.Apply(e)
		switch e := e.(type) {
		case service.FeatureStartedEvent:
			featureStarted[e.FeatureID] = e
		case service.FeatureFinishedEvent:
			featureFinished[e.FeatureID] = e
		}
	}
	require.Contains(t, featureStarted, "a")
	require.Contains(t, featureFinished, "a")
	assert.True(t, featureStarted["a"].At.Equal(at.Add(1*time.Second)), "the first ScenarioStartedEvent's At")
	assert.True(t, featureFinished["a"].At.Equal(at.Add(5*time.Second)), "the last ScenarioFinishedEvent's At")
	assert.True(t, state.Feature("a").StartDate.Equal(featureStarted["a"].At))
	assert.True(t, state.Feature("a").CompletionDate.Equal(featureFinished["a"].At))

	assert.NotContains(t, featureStarted, "b")
	require.Contains(t, featureFinished, "b")
	assert.True(t, state.Feature("b").StartDate.IsZero())
	assert.True(t, state.Feature("b").CompletionDate.Equal(featureFinished["b"].At))
}

func TestFeatureEventPublisherConcurrent(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		// Arrange
		const scenarios = 16
		at := time.Now()
		var events []service.Event
		delivery := make(chan struct{}, 1)
		// publish is slow behind a 1-slot turn, as the run's delivery is.
		publish := func(e service.Event) {
			delivery <- struct{}{}
			defer func() { <-delivery }()
			time.Sleep(time.Millisecond)
			events = append(events, e)
		}
		l := newFeatureEventPublisher(publish, plannedIn("a", scenarios))

		// Act
		var wg sync.WaitGroup
		for line := int64(1); line <= scenarios; line++ {
			wg.Go(func() {
				l.scenarioStarted(startedIn("a", line, at))
				time.Sleep(time.Millisecond)
				l.scenarioFinished(finishedIn("a", line, at))
			})
		}
		wg.Wait()

		// Assert
		trace := featureTrace(events)
		count := map[string]int{}
		for _, line := range trace {
			count[line[:2]]++
		}
		assert.Equal(t, map[string]int{"FS": 1, "S ": scenarios, "F ": scenarios, "FF": 1}, count)
		require.Len(t, trace, 2*scenarios+2)
		assert.Equal(t, "FS a", trace[0])
		assert.Equal(t, "FF a", trace[len(trace)-1])
	})
}
