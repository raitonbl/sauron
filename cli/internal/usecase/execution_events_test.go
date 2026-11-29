package usecase

import (
	"bytes"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"testing"
	"unicode/utf8"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/raitonbl/sauron/cli/internal/event"
	"github.com/raitonbl/sauron/cli/internal/service"
)

// payloadOf decodes a published envelope and returns its type and its event.
func payloadOf(t *testing.T, e StreamEvent) (string, map[string]any) {
	t.Helper()
	var env struct {
		EventType string         `json:"eventType"`
		Event     map[string]any `json:"event"`
	}
	require.NoError(t, json.Unmarshal(e.Data, &env))
	require.Equal(t, e.Type, env.EventType)
	return env.EventType, env.Event
}

func typesOf(t *testing.T, events []StreamEvent) []string {
	t.Helper()
	out := make([]string, 0, len(events))
	for _, e := range events {
		typ, _ := payloadOf(t, e)
		out = append(out, typ)
	}
	return out
}

func TestExecutionNotifyPublishes(t *testing.T) {
	started, sc := runEvents(t)
	a, b := sc[0], sc[1]
	stepStarted := service.StepStartedEvent{Scenario: a, Index: 0, SpanID: "0102030405060708", At: atSecond(2)}
	stepPassed := service.StepFinishedEvent{Scenario: a, Index: 0, Status: service.StepStatusPassed, At: atSecond(3)}
	upToA := []service.Event{started, service.ScenarioStartedEvent{Scenario: a, At: atSecond(1)}}

	tests := []struct {
		name     string
		before   []service.Event
		given    service.Event
		overview []string
		scoped   []string
		assert   func(t *testing.T, e *execution, scoped []map[string]any)
	}{
		{
			name:     "RunStartedEvent",
			given:    started,
			overview: []string{EventTypeExecutionStateChange},
			scoped:   []string{EventTypeExecutionStateChange, EventTypeScenarioStateChange, EventTypeScenarioStateChange},
			assert: func(t *testing.T, _ *execution, scoped []map[string]any) {
				assert.Equal(t, "RUNNING", at(scoped[0], "execution.state"))
				assert.Equal(t, "2026-11-28T10:00:00Z", at(scoped[0], "execution.startDate"))
				assert.EqualValues(t, 2, at(scoped[0], "execution.scenarioCount.WAITING"))
				for _, p := range scoped[1:] {
					assert.Equal(t, testExecutionID, p["executionId"])
					assert.Equal(t, "WAITING", at(p, "scenario.state"))
					assert.Equal(t, "2026-11-28T10:00:00Z", at(p, "scenario.waitingDate"))
					assert.Nil(t, at(p, "scenario.step"))
					assert.Nil(t, at(p, "scenario.engine"))
					assert.Equal(t, testFeatureID, at(p, "feature.id"))
					assert.Equal(t, "Merge request pipelines", at(p, "feature.name"))
					assert.Equal(t, "gitlab/merge_request.feature", at(p, "feature.path"))
					assert.Equal(t, "WAITING", at(p, "feature.state"))
					assert.EqualValues(t, 2, at(p, "feature.scenarioCount.WAITING"))
					assert.EqualValues(t, 2, at(p, "executionCount.WAITING"))
				}
				assert.Equal(t, testScenarioA, at(scoped[1], "scenario.id"))
				assert.Equal(t, testScenarioB, at(scoped[2], "scenario.id"))
			},
		},
		{
			name:     "ScenarioStartedEvent",
			before:   []service.Event{started},
			given:    service.ScenarioStartedEvent{Scenario: a, At: atSecond(1)},
			overview: []string{EventTypeExecutionAttributeValueChange},
			scoped:   []string{EventTypeScenarioStateChange},
			assert: func(t *testing.T, _ *execution, scoped []map[string]any) {
				p := scoped[0]
				assert.Equal(t, "RUNNING", at(p, "scenario.state"))
				assert.Equal(t, "RUNNING", at(p, "feature.state"))
				assert.Equal(t, "2026-11-28T10:00:01Z", at(p, "feature.startDate"))
				assert.EqualValues(t, 1, at(p, "feature.scenarioCount.RUNNING"))
			},
		},
		{
			name:   "StepStartedEvent",
			before: upToA,
			given:  stepStarted,
			scoped: []string{EventTypeScenarioAttributeValueChange},
			assert: func(t *testing.T, _ *execution, scoped []map[string]any) {
				p := scoped[0]
				assert.EqualValues(t, 0, at(p, "scenario.currentStep.index"))
				assert.Equal(t, "When", at(p, "scenario.currentStep.keyword"))
				assert.EqualValues(t, 0, at(p, "scenario.finishedStepCount"))
				assert.Equal(t, "RUNNING", at(p, "step.state"))
				assert.NotContains(t, p, "engine")
			},
		},
		{
			name:   "StepFinishedEvent",
			before: append(slices.Clone(upToA), stepStarted),
			given:  stepPassed,
			scoped: []string{EventTypeScenarioAttributeValueChange},
			assert: func(t *testing.T, _ *execution, scoped []map[string]any) {
				p := scoped[0]
				assert.EqualValues(t, 1, at(p, "scenario.finishedStepCount"))
				assert.Nil(t, at(p, "scenario.currentStep"))
				assert.Equal(t, "PASSED", at(p, "step.state"))
				assert.EqualValues(t, 1000, at(p, "step.duration"))
			},
		},
		{
			name:   "ScenarioEngineActivityChangedEvent",
			before: append(slices.Clone(upToA), stepStarted),
			given:  service.ScenarioEngineActivityChangedEvent{Scenario: a, Activity: testActivity(), At: atSecond(2)},
			scoped: []string{EventTypeScenarioAttributeValueChange},
			assert: func(t *testing.T, _ *execution, scoped []map[string]any) {
				p := scoped[0]
				assert.Equal(t, "sauron/cancel-old-91c2d0", at(p, "engine.branch"))
				assert.NotContains(t, p, "step")
				assert.EqualValues(t, 0, at(p, "scenario.currentStep.index"))
			},
		},
		{
			name:     "ScenarioFinishedEvent",
			before:   upToA,
			given:    scenarioFinished(a, service.OutcomePassed, nil, 4),
			overview: []string{EventTypeExecutionAttributeValueChange},
			scoped:   []string{EventTypeScenarioStateChange},
			assert: func(t *testing.T, _ *execution, scoped []map[string]any) {
				p := scoped[0]
				assert.Equal(t, "PASSED", at(p, "scenario.state"))
				assert.EqualValues(t, 1, at(p, "executionCount.PASSED"))
				assert.Nil(t, at(p, "feature.completionDate"))
				assert.Equal(t, "RUNNING", at(p, "feature.state"))
			},
		},
		{
			name: "ScenarioFinishedEvent of the feature's last scenario",
			before: append(slices.Clone(upToA), scenarioFinished(a, service.OutcomePassed, nil, 4),
				service.ScenarioStartedEvent{Scenario: b, At: atSecond(5)}),
			given:    scenarioFinished(b, service.OutcomeFailed, nil, 6),
			overview: []string{EventTypeExecutionAttributeValueChange},
			scoped:   []string{EventTypeScenarioStateChange},
			assert: func(t *testing.T, _ *execution, scoped []map[string]any) {
				p := scoped[0]
				assert.Equal(t, "FAILED", at(p, "scenario.state"))
				assert.Equal(t, "2026-11-28T10:00:06Z", at(p, "feature.completionDate"))
				assert.Equal(t, "FAILED", at(p, "feature.state"))
			},
		},
		{
			name:   "RunCancellingEvent",
			before: upToA,
			given:  service.RunCancellingEvent{At: atSecond(2)},
			assert: func(t *testing.T, e *execution, _ []map[string]any) {
				assert.Equal(t, service.StateCancelling, e.state.State)
			},
		},
		{
			name:   "RunFinishedEvent",
			before: upToA,
			given:  service.RunFinishedEvent{At: atSecond(2)},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Arrange
			bus := newAPIEventBus()
			e := newTestExecution(t, bus)
			for _, ev := range tt.before {
				e.notify(ev)
			}
			overview := watch(bus, "", "")
			scoped := watch(bus, "", testExecutionID)

			// Act
			e.notify(tt.given)

			// Assert
			gotOverview, _ := queued(overview)
			gotScoped, _ := queued(scoped)
			assert.Equal(t, tt.overview, nilIfEmpty(typesOf(t, gotOverview)))
			assert.Equal(t, tt.scoped, nilIfEmpty(typesOf(t, gotScoped)))
			payloads := make([]map[string]any, 0, len(gotScoped))
			for _, s := range gotScoped {
				_, p := payloadOf(t, s)
				payloads = append(payloads, p)
			}
			if tt.assert != nil {
				tt.assert(t, e, payloads)
			}
		})
	}
}

func nilIfEmpty(s []string) []string {
	if len(s) == 0 {
		return nil
	}
	return s
}

func TestExecutionNotifyCutsALongStepError(t *testing.T) {
	// Arrange
	started, sc := runEvents(t)
	bus := newAPIEventBus()
	e := newTestExecution(t, bus)
	long := string(bytes.Repeat([]byte("a"), maxErrorBytes-1)) + string(bytes.Repeat([]byte("é"), 6000))
	for _, ev := range []service.Event{started, service.ScenarioStartedEvent{Scenario: sc[0], At: atSecond(1)},
		service.StepStartedEvent{Scenario: sc[0], Index: 0, At: atSecond(2)}} {
		e.notify(ev)
	}

	// Act
	e.notify(service.StepFinishedEvent{Scenario: sc[0], Index: 0, Status: service.StepStatusFailed, Err: errors.New(long), At: atSecond(3)})
	e.notify(scenarioFinished(sc[0], service.OutcomeFailed, errors.New(long), 4))

	// Assert
	var got Scenario
	for s := range e.state.Scenarios() {
		if s.Scenario.Id == testScenarioA {
			got = scenarioOf(s, true)
		}
	}
	stepErr := got.Step[0].Error
	assert.LessOrEqual(t, len(stepErr), maxErrorBytes)
	assert.Greater(t, len(stepErr), maxErrorBytes-4)
	assert.True(t, utf8.ValidString(stepErr))
	assert.Empty(t, got.Error, "the scenario's error repeats the step's and is not kept twice")
}

func TestExecutionMasksEveryErrorItKeeps(t *testing.T) {
	leak := errors.New("GET https://gitlab.example/api?private_token=" + testSecret + ": 401")
	tests := []struct {
		name string
		act  func(e *execution, sc []service.Scenario)
	}{
		{
			name: "a step's error",
			act: func(e *execution, sc []service.Scenario) {
				e.notify(service.StepFinishedEvent{Scenario: sc[0], Index: 0, Status: service.StepStatusFailed, Err: leak, At: atSecond(3)})
				e.notify(scenarioFinished(sc[0], service.OutcomeFailed, leak, 4))
			},
		},
		{
			name: "a scenario's error no step holds",
			act: func(e *execution, sc []service.Scenario) {
				e.notify(service.StepFinishedEvent{Scenario: sc[0], Index: 0, Status: service.StepStatusPassed, At: atSecond(3)})
				e.notify(scenarioFinished(sc[0], service.OutcomeErrored, leak, 4))
			},
		},
		{
			name: "the launcher's error",
			act:  func(e *execution, _ []service.Scenario) { e.finish(nil, leak) },
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Arrange
			started, sc := runEvents(t)
			bus := newAPIEventBus()
			sub := watch(bus, "", "")
			e := newTestExecution(t, bus)
			for _, ev := range []service.Event{started, service.ScenarioStartedEvent{Scenario: sc[0], At: atSecond(1)},
				service.StepStartedEvent{Scenario: sc[0], Index: 0, At: atSecond(2)}} {
				e.notify(ev)
			}

			// Act
			tt.act(e, sc)

			// Assert
			kept := []any{e.snapshot()}
			for s := range e.state.Scenarios() {
				kept = append(kept, scenarioOf(s, true))
			}
			data, err := json.Marshal(kept)
			require.NoError(t, err)
			events, _ := queued(sub)
			for _, ev := range events {
				data = append(data, ev.Data...)
			}
			assert.NotContains(t, string(data), testSecret)
			assert.Contains(t, string(data), "private_token=***")
		})
	}
}

func TestExecutionNotifyNeverBlocks(t *testing.T) {
	// Arrange
	started, sc := runEvents(t)
	bus := newAPIEventBus()
	e := newTestExecution(t, bus)
	e.notify(started)
	e.notify(service.ScenarioStartedEvent{Scenario: sc[0], At: atSecond(1)})
	stalled := watch(bus, "", testExecutionID)

	// Act
	for i := range 500 {
		e.notify(service.StepStartedEvent{Scenario: sc[0], Index: 0, At: atSecond(2 + i)})
		e.notify(service.StepFinishedEvent{Scenario: sc[0], Index: 0, Status: service.StepStatusPassed, At: atSecond(2 + i)})
	}

	// Assert
	_, open := queued(stalled)
	assert.False(t, open)
}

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
		{eventType: EventTypeExecutionCreate, payload: func() any { return &executionPayload{} }},
		{eventType: EventTypeExecutionStateChange, payload: func() any { return &executionPayload{} }},
		{eventType: EventTypeExecutionAttributeValueChange, payload: func() any { return &executionCountsPayload{} }},
		{eventType: EventTypeExecutionDelete, payload: func() any { return &executionRefPayload{} }},
		{eventType: EventTypeScenarioStateChange, payload: func() any { return &scenarioStatePayload{} }},
		{eventType: EventTypeScenarioAttributeValueChange, payload: func() any { return &scenarioAttributePayload{} }},
		{eventType: EventTypeStreamReset, payload: func() any { return &struct{}{} }, reset: true},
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
			payload: executionRefPayload{Execution: executionRef{ID: "01KB5Q2Z8G0000000000000000"}},
			want:    `{"execution":{"id":"01KB5Q2Z8G0000000000000000"}}`,
		},
		{
			name:    "an empty struct",
			payload: struct{}{},
			want:    `{}`,
		},
		{
			name:    "HTML characters are escaped as v1 does",
			payload: executionRefPayload{Execution: executionRef{ID: "<a&b>"}},
			want:    `{"execution":{"id":"\u003ca\u0026b\u003e"}}`,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Act
			got := apiEventOf("X", service.AudienceExecution, EventTypeExecutionDelete, tt.payload)

			// Assert
			assert.Equal(t, service.APIEvent{
				ExecutionID: "X",
				Audience:    service.AudienceExecution,
				Type:        EventTypeExecutionDelete,
				Data:        []byte(tt.want),
			}, got)
		})
	}
}

func TestAPIEventOfPanicsOnAnUnmarshallablePayload(t *testing.T) {
	// Act, Assert
	assert.PanicsWithValue(t, "api event: marshal ExecutionDeleteEvent: json: unsupported type: chan int", func() {
		apiEventOf("X", service.AudienceAll, EventTypeExecutionDelete, make(chan int))
	})
}

// watch subscribes on the bus itself, without the stage, so what is queued is read without waiting.
func watch(bus *event.Bus[service.APIEvent], lastEventID, executionID string) *event.Subscription[service.APIEvent] {
	return bus.Subscribe(lastEventID, event.WithFilter(acceptFor(executionID)))
}

// queued drains what sub holds now, each envelope through streamEventOf, and says whether it is still open.
func queued(sub *event.Subscription[service.APIEvent]) ([]StreamEvent, bool) {
	var got []StreamEvent
	for {
		select {
		case env, ok := <-sub.C():
			if !ok {
				return got, false
			}
			e, _ := streamEventOf(env)
			got = append(got, e)
		default:
			return got, true
		}
	}
}
