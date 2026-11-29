package usecase

import (
	"bytes"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"testing"
	"time"

	messages "github.com/cucumber/messages/go/v34"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/raitonbl/sauron/cli/internal/event"
	"github.com/raitonbl/sauron/cli/internal/service"
)

// keyPaths is every key path of a JSON value: objects joined by '.', array elements as "[]".
func keyPaths(prefix string, v any, out map[string]bool) {
	switch v := v.(type) {
	case map[string]any:
		for k, child := range v {
			p := k
			if prefix != "" {
				p = prefix + "." + k
			}
			out[p] = true
			keyPaths(p, child, out)
		}
	case []any:
		for _, child := range v {
			keyPaths(prefix+"[]", child, out)
		}
	}
}

func keyPathsOf(t *testing.T, data []byte) []string {
	t.Helper()
	var v any
	require.NoError(t, json.Unmarshal(data, &v))
	set := map[string]bool{}
	keyPaths("", v, set)
	out := make([]string, 0, len(set))
	for k := range set {
		out = append(out, k)
	}
	slices.Sort(out)
	return out
}

// TestEventPayloadsMatchTheGoldenFixtures is the drift alarm between the published payloads and the
// UI's hand-written fixtures: each fixture decodes into the payload this package publishes, with
// no key unknown to it, and marshals back with the same key paths.
func TestEventPayloadsMatchTheGoldenFixtures(t *testing.T) {
	tests := []struct {
		eventType string
		payload   func() any
		reset     bool
	}{
		{eventType: eventTypeExecutionCreate, payload: func() any { return &executionCreateEvent{} }},
		{eventType: eventTypeExecutionStateChange, payload: func() any { return &executionStateChangeEvent{} }},
		{eventType: eventTypeExecutionAttributeValueChange, payload: func() any { return &executionAttributeValueChangeEvent{} }},
		{eventType: eventTypeExecutionDelete, payload: func() any { return &executionDeleteEvent{} }},
		{eventType: eventTypeScenarioStateChange, payload: func() any { return &scenarioStateChangeEvent{} }},
		{eventType: eventTypeScenarioAttributeValueChange, payload: func() any { return &scenarioAttributeValueChangeEvent{} }},
		{eventType: eventTypeStreamReset, payload: func() any { return &struct{}{} }, reset: true},
	}
	for _, tt := range tests {
		t.Run(tt.eventType, func(t *testing.T) {
			// Arrange
			golden, err := os.ReadFile(filepath.Join("..", "server", "rest", "testdata", "golden", "event", tt.eventType+".json"))
			require.NoError(t, err)
			var env streamEnvelope
			require.NoError(t, json.Unmarshal(golden, &env))
			payload := tt.payload()
			dec := json.NewDecoder(bytes.NewReader(env.Event))
			dec.DisallowUnknownFields()

			// Act
			require.NoError(t, dec.Decode(payload))
			published, _ := streamEventOf(event.Envelope[service.APIEvent]{
				ID:    env.EventID,
				At:    env.EventTime,
				Event: apiEventOf("", service.AudienceAll, env.EventType, payload),
				Reset: tt.reset,
			})

			// Assert
			assert.Equal(t, tt.eventType, env.EventType)
			assert.Equal(t, keyPathsOf(t, golden), keyPathsOf(t, published.Data))
		})
	}
}

func TestAPIEventOf(t *testing.T) {
	tests := []struct {
		name    string
		payload any
		want    string
	}{
		{
			name:    "a reference",
			payload: executionDeleteEvent{Execution: executionRef{ID: "01KB5Q2Z8G0000000000000000"}},
			want:    `{"execution":{"id":"01KB5Q2Z8G0000000000000000"}}`,
		},
		{
			name:    "an empty struct",
			payload: struct{}{},
			want:    `{}`,
		},
		{
			name:    "HTML characters are escaped as v1 does",
			payload: executionDeleteEvent{Execution: executionRef{ID: "<a&b>"}},
			want:    `{"execution":{"id":"\u003ca\u0026b\u003e"}}`,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Act
			got := apiEventOf("X", service.AudienceExecution, eventTypeExecutionDelete, tt.payload)

			// Assert
			assert.Equal(t, service.APIEvent{
				ExecutionID: "X",
				Audience:    service.AudienceExecution,
				Type:        eventTypeExecutionDelete,
				Data:        []byte(tt.want),
			}, got)
		})
	}
}

func TestAPIEventOfPanicsOnAnUnmarshallablePayload(t *testing.T) {
	// Act, Assert
	assert.PanicsWithValue(t, "usecase: encode ExecutionDeleteEvent: json: unsupported type: chan int", func() {
		apiEventOf("X", service.AudienceAll, eventTypeExecutionDelete, make(chan int))
	})
}

func mustJSON(t *testing.T, v any) string {
	t.Helper()
	data, err := json.Marshal(v)
	require.NoError(t, err)
	return string(data)
}

func TestEncodeExecutionChange(t *testing.T) {
	started, sc := runEvents(t)
	var state service.RunState
	state.Apply(started)
	state.Apply(service.ScenarioStartedEvent{Scenario: sc[0], At: atSecond(1)})
	created := service.ExecutionSnapshot{
		ID: testExecutionID, Name: "Release check", Path: "/home/dev/features", ReportDirectory: "/home/dev/report",
		Parameters: map[string]string{"version": "1"}, MaximumConcurrency: 2,
		State: service.StateStarting, CreationDate: testNow, EventID: "01JDZ8BBBBBBBBBBBBBBBBBBBB",
	}
	counted := created
	counted.Count = service.ScenarioCount{Waiting: 1, Running: 1}
	createdData := `{"execution":{"id":"` + testExecutionID + `","name":"Release check","path":"/home/dev/features","parameters":{"version":"1"},"maximumConcurrency":2,"reportDirectory":"/home/dev/report","state":"STARTING","creationDate":"` + testNow.UTC().Format(time.RFC3339Nano) + `","scenarioCount":{"WAITING":0,"RUNNING":0,"PASSED":0,"FAILED":0,"ERRORED":0,"SKIPPED":0,"CANCELLED":0}}}`

	tests := []struct {
		name         string
		given        service.ExecutionChange
		wantType     string
		wantAudience service.Audience
		wantData     string
	}{
		{
			name:     "created",
			given:    service.ExecutionChange{Kind: service.ExecutionCreated, Execution: created},
			wantType: "ExecutionCreateEvent", wantAudience: service.AudienceAll,
			wantData: createdData,
		},
		{
			name:     "state changed",
			given:    service.ExecutionChange{Kind: service.ExecutionStateChanged, Execution: created},
			wantType: "ExecutionStateChangeEvent", wantAudience: service.AudienceAll,
			wantData: createdData,
		},
		{
			name:     "counts",
			given:    service.ExecutionChange{Kind: service.ExecutionCountsChanged, Execution: counted},
			wantType: "ExecutionAttributeValueChangeEvent", wantAudience: service.AudienceOverview,
			wantData: `{"execution":{"id":"` + testExecutionID + `","scenarioCount":{"WAITING":1,"RUNNING":1,"PASSED":0,"FAILED":0,"ERRORED":0,"SKIPPED":0,"CANCELLED":0}}}`,
		},
		{
			name:     "deleted",
			given:    service.ExecutionChange{Kind: service.ExecutionDeleted, Execution: created},
			wantType: "ExecutionDeleteEvent", wantAudience: service.AudienceAll,
			wantData: `{"execution":{"id":"` + testExecutionID + `"}}`,
		},
		{
			name: "scenario state",
			given: service.ExecutionChange{
				Kind: service.ScenarioStateChanged, Execution: counted, Run: &state, Scenario: state.Scenario(testScenarioA),
			},
			wantType: "ScenarioStateChangeEvent", wantAudience: service.AudienceExecution,
			wantData: mustJSON(t, scenarioStateChangeEventOf(testExecutionID, &state, state.Scenario(testScenarioA))),
		},
		{
			name: "scenario attribute",
			given: service.ExecutionChange{
				Kind: service.ScenarioAttributeChanged, Execution: counted, Scenario: state.Scenario(testScenarioA), Activity: true,
			},
			wantType: "ScenarioAttributeValueChangeEvent", wantAudience: service.AudienceExecution,
			wantData: mustJSON(t, scenarioAttributeValueChangeEventOf(testExecutionID, state.Scenario(testScenarioA), nil, true)),
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Arrange
			given := tt.given

			// Act
			got := encodeExecutionChange(given)

			// Assert
			assert.Equal(t, testExecutionID, got.ExecutionID)
			assert.Equal(t, tt.wantType, got.Type)
			assert.Equal(t, tt.wantAudience, got.Audience)
			assert.Equal(t, tt.wantData, string(got.Data))
		})
	}
}

func TestEncodeExecutionChangePanicsOnAnUnknownKind(t *testing.T) {
	// Act, Assert
	assert.PanicsWithValue(t, "usecase: encode: unknown change kind 0", func() {
		encodeExecutionChange(service.ExecutionChange{})
	})
}

// The golden fixtures' run: one feature of seven scenarios beside another of twenty, the fixtures' scenario running
// its fourth step of five.
const (
	goldenExecutionID = "01M8GP3TQRW088ZJQAN1ZWNZ86"
	goldenFeatureID   = "01M8GP3VQ0XV756EAVK8JAZM6J"
	goldenScenarioID  = "01M8GP3WPC7BESTJQ5A2C701EV"
)

func goldenAt(clock string) time.Time {
	at, _ := time.Parse(time.TimeOnly, clock)
	return time.Date(2026, 11, 28, at.Hour(), at.Minute(), at.Second(), 0, time.UTC)
}

func goldenScenario(id, featureID string, src service.Source, line int64, steps ...string) service.PlannedScenario {
	pickle := &messages.Pickle{Id: id, Name: "scenario " + id, Location: &messages.Location{Line: line}}
	keywords := make([]string, len(steps))
	for i, text := range steps {
		pickle.Steps = append(pickle.Steps, &messages.PickleStep{Text: text})
		keywords[i] = "Given"
	}
	return service.PlannedScenario{Scenario: service.Scenario{Source: src, Pickle: pickle}, FeatureID: featureID, Keywords: keywords}
}

// goldenFillers plans, for each state, that many scenarios of the feature, and the events that put them there:
// started at startAt, finished at startAt plus a second.
func goldenFillers(featureID string, src service.Source, firstLine int64, startAt time.Time, count map[service.State]int) ([]service.PlannedScenario, []service.Event) {
	var planned []service.PlannedScenario
	var events []service.Event
	line := firstLine
	for _, state := range []service.State{
		service.StateWaiting, service.StateRunning, service.StatePassed, service.StateFailed,
		service.StateErrored, service.StateSkipped, service.StateCancelled,
	} {
		for range count[state] {
			p := goldenScenario(fmt.Sprintf("%s-%d", featureID, line), featureID, src, line)
			line++
			planned = append(planned, p)
			if state == service.StateWaiting {
				continue
			}
			if state != service.StateSkipped {
				events = append(events, service.ScenarioStartedEvent{Scenario: p.Scenario, At: startAt})
			}
			if state != service.StateRunning {
				events = append(events, service.ScenarioFinishedEvent{
					Result: service.ScenarioResult{Scenario: p.Scenario, Outcome: service.Outcome(state)},
					At:     startAt.Add(time.Second),
				})
			}
		}
	}
	return planned, events
}

// goldenRun folds the golden fixtures' run and returns it.
func goldenRun() *service.RunState {
	src := service.Source{Path: "/home/dev/cli/features/gitlab/merge_request.feature", Collection: "gitlab"}
	other := service.Source{Path: "/home/dev/cli/features/github/push.feature", Collection: "github"}
	sc := goldenScenario(goldenScenarioID, goldenFeatureID, src, 33,
		"a merge request is open", "its pipeline is running", "a commit is pushed", "a second commit is pushed", "the old pipeline is cancelled")
	sc.Scenario.Name = "New push cancels the old pipeline"
	sc.Scenario.Tags = []*messages.PickleTag{{Name: "@gitlab"}, {Name: "@slow"}}
	sc.Group = "gitlab"
	sc.Keywords = []string{"Given", "And", "When", "And", "Then"}
	fillers, fillerEvents := goldenFillers(goldenFeatureID, src, 100, goldenAt("09:00:22"), map[service.State]int{
		service.StateWaiting: 2, service.StateRunning: 1, service.StatePassed: 2, service.StateFailed: 1,
	})
	others, otherEvents := goldenFillers("01M8GP3VQ0OTHERFEATURE0000", other, 1, goldenAt("09:00:05"), map[service.State]int{
		service.StateWaiting: 6, service.StateRunning: 1, service.StatePassed: 9, service.StateFailed: 1,
		service.StateErrored: 1, service.StateSkipped: 1, service.StateCancelled: 1,
	})
	events := []service.Event{service.RunStartedEvent{
		RunID: goldenExecutionID, Name: "Release check", Path: "/home/dev/cli/features", At: goldenAt("09:00:00"),
		Features: []service.PlannedFeature{
			{ID: goldenFeatureID, Name: "Merge request pipelines", Description: "Pipelines for merge requests", Source: src},
			{ID: "01M8GP3VQ0OTHERFEATURE0000", Name: "Push pipelines", Source: other},
		},
		Scenarios: append(append([]service.PlannedScenario{sc}, fillers...), others...),
	}}
	events = append(events, otherEvents...)
	events = append(events, fillerEvents...)
	events = append(events, service.ScenarioStartedEvent{Scenario: sc.Scenario, At: goldenAt("09:01:22")})
	for i := range 3 {
		events = append(events,
			service.StepStartedEvent{Scenario: sc.Scenario, Index: i, At: goldenAt("09:01:22")},
			service.StepFinishedEvent{Scenario: sc.Scenario, Index: i, Status: service.StepStatusPassed, At: goldenAt("09:01:24")},
		)
	}
	events = append(events,
		service.StepStartedEvent{Scenario: sc.Scenario, Index: 3, At: goldenAt("09:01:28")},
		service.ScenarioEngineActivityChangedEvent{Scenario: sc.Scenario, At: goldenAt("09:01:29"), Activity: service.EngineActivity{
			Branch: "sauron/cancel-old-91c2d0", Commit: "a17c3e9",
			MergeRequestID: 483, MergeRequestURL: "https://gitlab.example/acme/app/-/merge_requests/483",
			GitEvent: "push", GitEventAt: goldenAt("09:00:30"),
			Workflows: []service.WorkflowRun{
				{ID: "91851", URL: "https://gitlab.example/acme/app/-/pipelines/91851"},
				{ID: "91852", URL: "https://gitlab.example/acme/app/-/pipelines/91852"},
			},
		}},
	)
	state := &service.RunState{}
	for _, e := range events {
		state.Apply(e)
	}
	return state
}

// TestEncodeExecutionChangeMatchesTheGoldenFixtures holds the encoder to the frozen payloads: each change built from
// the fixtures' run encodes to its fixture's event. StreamResetEvent is the stream's own, not the encoder's.
func TestEncodeExecutionChangeMatchesTheGoldenFixtures(t *testing.T) {
	run := goldenRun()
	sc := run.Scenario(goldenScenarioID)
	starting := service.ExecutionSnapshot{
		ID: goldenExecutionID, Name: "Release check", Path: "/home/dev/cli/features",
		ReportDirectory: "/home/dev/cli/reports/release-check", Parameters: map[string]string{"version": "0.1.0"},
		MaximumConcurrency: 4, State: service.StateStarting, CreationDate: goldenAt("08:59:55"), EventID: "01M8GP57N8D72FM5VP5V1KK7QG",
	}
	running := starting
	running.State, running.StartDate, running.Count = service.StateRunning, goldenAt("09:00:00"), run.Count
	deleted := starting
	deleted.ID = "01M8BAETC07QT5WZKGV0WAVGKE"

	tests := []struct {
		eventType    string
		given        service.ExecutionChange
		wantAudience service.Audience
	}{
		{
			eventType:    "ExecutionCreateEvent",
			given:        service.ExecutionChange{Kind: service.ExecutionCreated, Execution: starting},
			wantAudience: service.AudienceAll,
		},
		{
			eventType:    "ExecutionStateChangeEvent",
			given:        service.ExecutionChange{Kind: service.ExecutionStateChanged, Execution: running},
			wantAudience: service.AudienceAll,
		},
		{
			eventType:    "ExecutionAttributeValueChangeEvent",
			given:        service.ExecutionChange{Kind: service.ExecutionCountsChanged, Execution: running},
			wantAudience: service.AudienceOverview,
		},
		{
			eventType:    "ExecutionDeleteEvent",
			given:        service.ExecutionChange{Kind: service.ExecutionDeleted, Execution: deleted},
			wantAudience: service.AudienceAll,
		},
		{
			eventType:    "ScenarioStateChangeEvent",
			given:        service.ExecutionChange{Kind: service.ScenarioStateChanged, Execution: running, Run: run, Scenario: sc},
			wantAudience: service.AudienceExecution,
		},
		{
			eventType: "ScenarioAttributeValueChangeEvent",
			given: service.ExecutionChange{
				Kind: service.ScenarioAttributeChanged, Execution: running, Run: run, Scenario: sc, Step: &sc.Steps[3], Activity: true,
			},
			wantAudience: service.AudienceExecution,
		},
	}
	for _, tt := range tests {
		t.Run(tt.eventType, func(t *testing.T) {
			// Arrange
			golden, err := os.ReadFile(filepath.Join("..", "server", "rest", "testdata", "golden", "event", tt.eventType+".json"))
			require.NoError(t, err)
			var env streamEnvelope
			require.NoError(t, json.Unmarshal(golden, &env))

			// Act
			got := encodeExecutionChange(tt.given)

			// Assert
			assert.Equal(t, env.EventType, got.Type)
			assert.Equal(t, tt.wantAudience, got.Audience)
			assert.JSONEq(t, string(env.Event), string(got.Data))
		})
	}
}
