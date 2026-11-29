package usecase

import (
	"context"
	"encoding/json"
	"testing"
	"testing/synctest"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/raitonbl/sauron/cli/internal/event"
	"github.com/raitonbl/sauron/cli/internal/service"
)

func TestSubscribeEventsUseCase(t *testing.T) {
	tests := []struct {
		name     string
		req      func(executionID string) SubscribeEventsRequest
		act      func(t *testing.T, r *executionRegistry, l *launches, e *execution)
		wantType string
		wantKind ErrorKind
	}{
		{
			name: "every execution",
			req:  func(string) SubscribeEventsRequest { return SubscribeEventsRequest{} },
			act: func(t *testing.T, r *executionRegistry, l *launches, _ *execution) {
				createRunning(t, r, l, "Second")
			},
			wantType: EventTypeExecutionCreate,
		},
		{
			name: "one execution",
			req:  func(id string) SubscribeEventsRequest { return SubscribeEventsRequest{ExecutionID: id} },
			act: func(t *testing.T, _ *executionRegistry, _ *launches, e *execution) {
				_, sc := runEvents(t)
				e.Notify(service.ScenarioStartedEvent{Scenario: sc[0], At: atSecond(1)})
			},
			wantType: EventTypeScenarioStateChange,
		},
		{
			name: "unknown execution",
			req: func(string) SubscribeEventsRequest {
				return SubscribeEventsRequest{ExecutionID: "01ARZ3NDEKTSV4RRFFQ69G5FAV"}
			},
			wantKind: ErrorKindInvalid,
		},
		{
			name: "stale last event id",
			req: func(string) SubscribeEventsRequest {
				return SubscribeEventsRequest{LastEventID: "01ARZ3NDEKTSV4RRFFQ69G5FAV"}
			},
			wantType: EventTypeStreamReset,
		},
		{
			name: "stale last event id, one execution",
			req: func(id string) SubscribeEventsRequest {
				return SubscribeEventsRequest{LastEventID: "01ARZ3NDEKTSV4RRFFQ69G5FAV", ExecutionID: id}
			},
			wantType: EventTypeStreamReset,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Arrange
			r, l := startedRegistry(t)
			e := createRunning(t, r, l, "First")
			uc := NewSubscribeEventsUseCase(r, r.events)

			// Act
			got, err := uc.Execute(t.Context(), tt.req(e.view.ID))

			// Assert
			if tt.wantKind != 0 {
				assert.Nil(t, got)
				code, _, detail := refusal(t, err, tt.wantKind)
				assert.Equal(t, CodeInvalidRequest, code)
				assert.Equal(t, []FieldError{{Field: "executionId", Code: CodeNotFound, Reason: "no such execution"}}, detail)
				return
			}
			require.NoError(t, err)
			t.Cleanup(got.Close)
			if tt.act != nil {
				tt.act(t, r, l, e)
			}
			assert.Equal(t, tt.wantType, nextEvent(t, got.Events).Type)
		})
	}
}

func TestSubscribeEventsResetCarriesTheLastID(t *testing.T) {
	// Arrange
	r, l := startedRegistry(t)
	e := createRunning(t, r, l, "First")
	uc := NewSubscribeEventsUseCase(r, r.events)
	want := r.events.LastID()

	// Act
	got, err := uc.Execute(t.Context(), SubscribeEventsRequest{LastEventID: "01ARZ3NDEKTSV4RRFFQ69G5FAV"})
	require.NoError(t, err)
	t.Cleanup(got.Close)
	ev := nextEvent(t, got.Events)

	// Assert
	assert.Equal(t, EventTypeStreamReset, ev.Type)
	assert.Equal(t, want, ev.ID)
	var env streamEnvelope
	require.NoError(t, json.Unmarshal(ev.Data, &env))
	assert.Equal(t, want, env.EventID)

	// a reconnect from the reset's id resumes: its first event is the next one published, not a reset
	resumed, err := uc.Execute(t.Context(), SubscribeEventsRequest{LastEventID: ev.ID})
	require.NoError(t, err)
	t.Cleanup(resumed.Close)
	_, sc := runEvents(t)
	e.Notify(service.ScenarioStartedEvent{Scenario: sc[0], At: atSecond(1)})
	assert.Equal(t, EventTypeExecutionAttributeValueChange, nextEvent(t, resumed.Events).Type)
}

func TestSubscribeEventsFilterBeforeQueue(t *testing.T) {
	// Arrange
	r, l := startedRegistry(t)
	first := createRunning(t, r, l, "First").view.ID
	second := createRunning(t, r, l, "Second").view.ID
	uc := NewSubscribeEventsUseCase(r, r.events)
	got, err := uc.Execute(t.Context(), SubscribeEventsRequest{ExecutionID: first})
	require.NoError(t, err)
	t.Cleanup(got.Close)

	// Act: more events of another execution than a subscription holds, then one of its own
	others := make([]string, 0, 300)
	for range 300 {
		others = append(others, r.events.Publish(apiEventOf(second, service.AudienceExecution,
			EventTypeScenarioStateChange, scenarioStatePayload{ExecutionID: second})))
	}
	want := r.events.Publish(apiEventOf(first, service.AudienceExecution,
		EventTypeScenarioStateChange, scenarioStatePayload{ExecutionID: first}))

	// Assert: the subscription was not dropped, and the replay is filtered too
	assert.Equal(t, want, nextEvent(t, got.Events).ID)
	got.Close()
	replayed, err := uc.Execute(t.Context(), SubscribeEventsRequest{ExecutionID: first, LastEventID: others[0]})
	require.NoError(t, err)
	t.Cleanup(replayed.Close)
	assert.Equal(t, want, nextEvent(t, replayed.Events).ID)
}

func newTestBus() *event.Bus[service.APIEvent] {
	return event.New[service.APIEvent](event.WithReplay(4096))
}

func TestAcceptFor(t *testing.T) {
	events := []service.APIEvent{
		{ExecutionID: "A", Audience: service.AudienceAll},
		{ExecutionID: "A", Audience: service.AudienceOverview},
		{ExecutionID: "A", Audience: service.AudienceExecution},
	}
	tests := []struct {
		name        string
		executionID string
		want        []bool
	}{
		{name: "without executionId", executionID: "", want: []bool{true, true, false}},
		{name: "with the execution's id", executionID: "A", want: []bool{true, false, true}},
		{name: "with another execution's id", executionID: "B", want: []bool{false, false, false}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Arrange
			accept := acceptFor(tt.executionID)

			// Act
			got := make([]bool, 0, len(events))
			for _, e := range events {
				got = append(got, accept(e))
			}

			// Assert
			assert.Equal(t, tt.want, got)
		})
	}
}

func TestStreamEventOf(t *testing.T) {
	at := time.Date(2026, 11, 28, 13, 0, 0, 0, time.FixedZone("CET", 3600))
	id := "01KB5Q2Z8G0000000000000000"
	tests := []struct {
		name string
		env  event.Envelope[service.APIEvent]
		want StreamEvent
	}{
		{
			name: "an event",
			env: event.Envelope[service.APIEvent]{ID: id, At: at, Event: service.APIEvent{
				Type: EventTypeExecutionDelete, Data: []byte(`{"execution":{"id":"X"}}`),
			}},
			want: StreamEvent{ID: id, Type: "ExecutionDeleteEvent", Data: []byte(
				`{"eventId":"01KB5Q2Z8G0000000000000000","eventTime":"2026-11-28T12:00:00Z","eventType":"ExecutionDeleteEvent","event":{"execution":{"id":"X"}}}`)},
		},
		{
			name: "a reset",
			env:  event.Envelope[service.APIEvent]{ID: id, At: at, Reset: true},
			want: StreamEvent{ID: id, Type: "StreamResetEvent", Data: []byte(
				`{"eventId":"01KB5Q2Z8G0000000000000000","eventTime":"2026-11-28T12:00:00Z","eventType":"StreamResetEvent","event":{}}`)},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Arrange
			env := tt.env

			// Act
			got, ok := streamEventOf(env)

			// Assert
			assert.Equal(t, tt.want, got)
			assert.True(t, ok)
		})
	}
}

func TestEnvelopeBytesMatchOnePassEncoding(t *testing.T) {
	at := time.Date(2026, 11, 28, 13, 0, 0, 0, time.FixedZone("CET", 3600))
	id := "01KB5Q2Z8G0000000000000000"
	tests := []struct {
		name    string
		payload any
	}{
		{name: "HTML characters, a line separator and a nil map", payload: executionPayload{Execution: Execution{Name: "<b>& </b>  "}}},
		{name: "execution counts", payload: executionCountsPayload{}},
		{name: "an execution reference", payload: executionRefPayload{}},
		{name: "a scenario state", payload: scenarioStatePayload{}},
		{name: "a scenario attribute with a nil step", payload: scenarioAttributePayload{}},
		{name: "an empty struct", payload: struct{}{}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Arrange
			onePass, err := json.Marshal(struct {
				EventID   string    `json:"eventId"`
				EventTime time.Time `json:"eventTime"`
				EventType string    `json:"eventType"`
				Event     any       `json:"event"`
			}{id, at.UTC(), "T", tt.payload})
			require.NoError(t, err)

			// Act
			got, _ := streamEventOf(event.Envelope[service.APIEvent]{
				ID: id, At: at, Event: apiEventOf("X", service.AudienceAll, "T", tt.payload),
			})

			// Assert
			assert.Equal(t, string(onePass), string(got.Data))
		})
	}
}

func TestSubscribeStageEnds(t *testing.T) {
	tests := []struct {
		name string
		end  func(bus *event.Bus[service.APIEvent], sub *EventSubscription, cancel context.CancelFunc)
	}{
		{
			name: "Close",
			end: func(_ *event.Bus[service.APIEvent], sub *EventSubscription, _ context.CancelFunc) {
				sub.Close()
				sub.Close()
			},
		},
		{
			name: "the caller's ctx ends",
			end:  func(_ *event.Bus[service.APIEvent], _ *EventSubscription, cancel context.CancelFunc) { cancel() },
		},
		{
			name: "the bus closes",
			end:  func(bus *event.Bus[service.APIEvent], _ *EventSubscription, _ context.CancelFunc) { bus.Close() },
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				// Arrange
				bus := newTestBus()
				ctx, cancel := context.WithCancel(t.Context())
				defer cancel()
				sub := subscribe(ctx, bus, "", "")
				bus.Publish(apiEventOf("A", service.AudienceAll, EventTypeExecutionDelete, struct{}{}))
				synctest.Wait()

				// Act
				tt.end(bus, sub, cancel)
				synctest.Wait()

				// Assert: a stage that did not end leaves the read blocked, which fails the bubble.
				for range sub.Events { //nolint:revive // drained until the stage closes it
				}
				_, open := <-sub.Events
				assert.False(t, open)
			})
		})
	}
}

func TestSubscribeResumes(t *testing.T) {
	// Arrange
	bus := newTestBus()
	t.Cleanup(bus.Close)
	ids := make([]string, 0, 3)
	for range 3 {
		ids = append(ids, bus.Publish(apiEventOf("A", service.AudienceAll, EventTypeExecutionDelete, struct{}{})))
	}

	// Act
	sub := subscribe(t.Context(), bus, ids[0], "")
	t.Cleanup(sub.Close)
	got := []string{nextEvent(t, sub.Events).ID, nextEvent(t, sub.Events).ID}

	// Assert
	assert.Equal(t, ids[1:], got)
}
