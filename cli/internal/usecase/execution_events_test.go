package usecase

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"slices"
	"testing"
	"time"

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
	assert.PanicsWithValue(t, "usecase: encode ExecutionDeleteEvent: json: unsupported type: chan int", func() {
		apiEventOf("X", service.AudienceAll, EventTypeExecutionDelete, make(chan int))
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
			wantData: mustJSON(t, scenarioStatePayloadOf(testExecutionID, &state, state.Scenario(testScenarioA))),
		},
		{
			name: "scenario attribute",
			given: service.ExecutionChange{
				Kind: service.ScenarioAttributeChanged, Execution: counted, Scenario: state.Scenario(testScenarioA), Activity: true,
			},
			wantType: "ScenarioAttributeValueChangeEvent", wantAudience: service.AudienceExecution,
			wantData: mustJSON(t, scenarioAttributePayloadOf(testExecutionID, state.Scenario(testScenarioA), nil, true)),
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
