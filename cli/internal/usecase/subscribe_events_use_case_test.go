package usecase

import (
	"context"
	"encoding/json"
	"testing"
	"testing/synctest"
	"time"

	"github.com/alitto/pond/v2"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"

	"github.com/raitonbl/sauron/cli/internal/service"
	servicemock "github.com/raitonbl/sauron/cli/internal/service/mock"
	"github.com/raitonbl/sauron/cli/pkg/event"
)

const staleEventID = "01ARZ3NDEKTSV4RRFFQ69G5FAV"

// expectSubscribe makes Subscribe open a subscription of bus with the filter the use case hands it.
func expectSubscribe(executions *servicemock.MockBasedExecutionService, bus *event.Bus[service.APIEvent], from any) {
	call := executions.On("Subscribe", from, mock.Anything)
	call.Run(func(args mock.Arguments) {
		accept, _ := args.Get(1).(func(service.APIEvent) bool)
		call.Return(bus.Subscribe(args.String(0), event.WithFilter(accept)))
	})
}

// streamed reads events until it closes or fails.
func streamed(t *testing.T, events <-chan StreamEvent) []StreamEvent {
	t.Helper()
	var got []StreamEvent
	for {
		select {
		case ev, ok := <-events:
			if !ok {
				return got
			}
			got = append(got, ev)
		case <-time.After(time.Second):
			require.FailNow(t, "the stream did not close")
		}
	}
}

// streamedEvent is a streamed event's type and payload, without the rest of its envelope.
type streamedEvent struct{ Type, Event string }

func TestSubscribeEventsUseCase(t *testing.T) {
	published := []service.APIEvent{
		{ExecutionID: "X", Audience: service.AudienceAll, Type: eventTypeExecutionStateChange, Data: []byte(`{"n":1}`)},
		{ExecutionID: "X", Audience: service.AudienceOverview, Type: eventTypeExecutionAttributeValueChange, Data: []byte(`{"n":2}`)},
		{ExecutionID: "X", Audience: service.AudienceExecution, Type: eventTypeScenarioStateChange, Data: []byte(`{"n":3}`)},
		{ExecutionID: "Y", Audience: service.AudienceAll, Type: eventTypeExecutionCreate, Data: []byte(`{"n":4}`)},
	}
	tests := []struct {
		name     string
		req      SubscribeEventsRequest
		setup    func(executions *servicemock.MockBasedExecutionService, bus *event.Bus[service.APIEvent])
		publish  []service.APIEvent
		want     []streamedEvent
		wantKind ErrorKind
	}{
		{
			name: "every execution",
			req:  SubscribeEventsRequest{},
			setup: func(executions *servicemock.MockBasedExecutionService, bus *event.Bus[service.APIEvent]) {
				expectSubscribe(executions, bus, "")
			},
			publish: published,
			want: []streamedEvent{
				{Type: eventTypeExecutionStateChange, Event: `{"n":1}`},
				{Type: eventTypeExecutionAttributeValueChange, Event: `{"n":2}`},
				{Type: eventTypeExecutionCreate, Event: `{"n":4}`},
			},
		},
		{
			name: "one execution",
			req:  SubscribeEventsRequest{ExecutionID: "X"},
			setup: func(executions *servicemock.MockBasedExecutionService, bus *event.Bus[service.APIEvent]) {
				executions.On("Get", "X").Return(service.ExecutionSnapshot{ID: "X"}, nil).Once()
				expectSubscribe(executions, bus, "")
			},
			publish: published,
			want: []streamedEvent{
				{Type: eventTypeExecutionStateChange, Event: `{"n":1}`},
				{Type: eventTypeScenarioStateChange, Event: `{"n":3}`},
			},
		},
		{
			name: "unknown execution",
			req:  SubscribeEventsRequest{ExecutionID: "X"},
			setup: func(executions *servicemock.MockBasedExecutionService, _ *event.Bus[service.APIEvent]) {
				executions.On("Get", "X").Return(service.ExecutionSnapshot{}, service.ErrNotFound).Once()
			},
			wantKind: ErrorKindInvalid,
		},
		{
			name: "stale last event id",
			req:  SubscribeEventsRequest{LastEventID: staleEventID},
			setup: func(executions *servicemock.MockBasedExecutionService, bus *event.Bus[service.APIEvent]) {
				expectSubscribe(executions, bus, staleEventID)
			},
			want: []streamedEvent{{Type: eventTypeStreamReset, Event: `{}`}},
		},
		{
			name: "stale last event id, one execution",
			req:  SubscribeEventsRequest{LastEventID: staleEventID, ExecutionID: "X"},
			setup: func(executions *servicemock.MockBasedExecutionService, bus *event.Bus[service.APIEvent]) {
				executions.On("Get", "X").Return(service.ExecutionSnapshot{ID: "X"}, nil).Once()
				expectSubscribe(executions, bus, staleEventID)
			},
			want: []streamedEvent{{Type: eventTypeStreamReset, Event: `{}`}},
		},
		{
			name: "the envelope",
			req:  SubscribeEventsRequest{},
			setup: func(executions *servicemock.MockBasedExecutionService, bus *event.Bus[service.APIEvent]) {
				expectSubscribe(executions, bus, "")
			},
			publish: []service.APIEvent{{
				ExecutionID: "X", Audience: service.AudienceAll,
				Type: "ExecutionDeleteEvent", Data: []byte(`{"execution":{"id":"X"}}`),
			}},
			want: []streamedEvent{{Type: "ExecutionDeleteEvent", Event: `{"execution":{"id":"X"}}`}},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				// Arrange: the bubble's clock stands still, so every envelope has its time
				bus := event.New[service.APIEvent](event.WithReplay(8))
				t.Cleanup(bus.Close)
				executions := &servicemock.MockBasedExecutionService{}
				tt.setup(executions, bus)
				uc := newSubscribeEventsUseCase(subscribeEventsUseCaseParams{Executions: executions, AppPondPool: newAppPondPool()})

				// Act
				got, err := uc.Execute(t.Context(), tt.req)

				// Assert
				if tt.wantKind != 0 {
					assert.Nil(t, got)
					code, _, detail := refusal(t, err, tt.wantKind)
					assert.Equal(t, CodeInvalidRequest, code)
					assert.Equal(t, []FieldError{{Field: "executionId", Code: CodeNotFound, Reason: "no such execution"}}, detail)
					executions.AssertNotCalled(t, "Subscribe", mock.Anything, mock.Anything)
					executions.AssertExpectations(t)
					return
				}
				require.NoError(t, err)
				t.Cleanup(got.Close)
				for _, e := range tt.publish {
					bus.Publish(e)
				}
				bus.Close()
				events := streamed(t, got.Events)
				received, data, want := streamedEnvelopes(t, events, tt.want)
				assert.Equal(t, tt.want, received)
				assert.Equal(t, want, data)
				executions.AssertExpectations(t)
			})
		})
	}
}

func TestSubscribeEventsUseCaseClose(t *testing.T) {
	// Arrange
	bus := newTestBus()
	t.Cleanup(bus.Close)
	executions := &servicemock.MockBasedExecutionService{}
	expectSubscribe(executions, bus, "")
	got, err := newSubscribeEventsUseCase(subscribeEventsUseCaseParams{Executions: executions, AppPondPool: newAppPondPool()}).Execute(t.Context(), SubscribeEventsRequest{})
	require.NoError(t, err)

	// Act
	got.Close()
	got.Close()

	// Assert
	assert.Empty(t, streamed(t, got.Events))
	executions.AssertExpectations(t)
}

func TestSubscribeEventsResetCarriesTheLastID(t *testing.T) {
	// Arrange
	bus := newTestBus()
	t.Cleanup(bus.Close)
	executions := &servicemock.MockBasedExecutionService{}
	expectSubscribe(executions, bus, mock.Anything)
	uc := newSubscribeEventsUseCase(subscribeEventsUseCaseParams{Executions: executions, AppPondPool: newAppPondPool()})
	want := bus.Publish(apiEventOf("X", service.AudienceAll, eventTypeExecutionCreate, struct{}{}))

	// Act
	got, err := uc.Execute(t.Context(), SubscribeEventsRequest{LastEventID: staleEventID})
	require.NoError(t, err)
	t.Cleanup(got.Close)
	ev := nextEvent(t, got.Events)

	// Assert
	assert.Equal(t, eventTypeStreamReset, ev.Type)
	assert.Equal(t, want, ev.ID)
	var env streamEnvelope
	require.NoError(t, json.Unmarshal(ev.Data, &env))
	assert.Equal(t, want, env.EventID)

	// a reconnect from the reset's id resumes: its first event is the next one published, not a reset
	resumed, err := uc.Execute(t.Context(), SubscribeEventsRequest{LastEventID: ev.ID})
	require.NoError(t, err)
	t.Cleanup(resumed.Close)
	next := bus.Publish(apiEventOf("X", service.AudienceOverview, eventTypeExecutionAttributeValueChange, struct{}{}))
	assert.Equal(t, StreamEvent{ID: next, Type: eventTypeExecutionAttributeValueChange}, withoutData(nextEvent(t, resumed.Events)))
}

func withoutData(ev StreamEvent) StreamEvent {
	ev.Data = nil
	return ev
}

func TestSubscribeEventsFilterBeforeQueue(t *testing.T) {
	// Arrange
	bus := newTestBus()
	t.Cleanup(bus.Close)
	executions := &servicemock.MockBasedExecutionService{}
	executions.On("Get", "X").Return(service.ExecutionSnapshot{ID: "X"}, nil)
	expectSubscribe(executions, bus, mock.Anything)
	uc := newSubscribeEventsUseCase(subscribeEventsUseCaseParams{Executions: executions, AppPondPool: newAppPondPool()})
	got, err := uc.Execute(t.Context(), SubscribeEventsRequest{ExecutionID: "X"})
	require.NoError(t, err)
	t.Cleanup(got.Close)

	// Act: more events of another execution than a subscription holds, then one of its own
	others := make([]string, 0, 300)
	for range 300 {
		others = append(others, bus.Publish(apiEventOf("Y", service.AudienceExecution,
			eventTypeScenarioStateChange, scenarioStateChangeEvent{ExecutionID: "Y"})))
	}
	want := bus.Publish(apiEventOf("X", service.AudienceExecution,
		eventTypeScenarioStateChange, scenarioStateChangeEvent{ExecutionID: "X"}))

	// Assert: the subscription was not dropped, and the replay is filtered too
	assert.Equal(t, want, nextEvent(t, got.Events).ID)
	got.Close()
	replayed, err := uc.Execute(t.Context(), SubscribeEventsRequest{ExecutionID: "X", LastEventID: others[0]})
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
				Type: eventTypeExecutionDelete, Data: []byte(`{"execution":{"id":"X"}}`),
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
		{name: "HTML characters, a line separator and a nil map", payload: executionCreateEvent{Execution: Execution{Name: "<b>& </b>  "}}},
		{name: "execution counts", payload: executionAttributeValueChangeEvent{}},
		{name: "an execution reference", payload: executionDeleteEvent{}},
		{name: "a scenario state", payload: scenarioStateChangeEvent{}},
		{name: "a scenario attribute with a nil step", payload: scenarioAttributeValueChangeEvent{}},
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
				sub, err := streamOf(ctx, newAppPondPool().Go, bus.Subscribe("", event.WithFilter(acceptFor(""))))
				require.NoError(t, err)
				bus.Publish(apiEventOf("A", service.AudienceAll, eventTypeExecutionDelete, struct{}{}))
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
		ids = append(ids, bus.Publish(apiEventOf("A", service.AudienceAll, eventTypeExecutionDelete, struct{}{})))
	}

	// Act
	sub, err := streamOf(t.Context(), newAppPondPool().Go, bus.Subscribe(ids[0], event.WithFilter(acceptFor(""))))
	require.NoError(t, err)
	t.Cleanup(sub.Close)
	got := []string{nextEvent(t, sub.Events).ID, nextEvent(t, sub.Events).ID}

	// Assert
	assert.Equal(t, ids[1:], got)
}

func TestSubscribeRefused(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		// Arrange
		bus := newTestBus()
		subscription := bus.Subscribe("", event.WithFilter(acceptFor("")))
		refuse := func(func()) error { return pond.ErrPoolStopped }

		// Act
		got, err := streamOf(t.Context(), refuse, subscription)

		// Assert: the subscription is closed, so a later publish reaches no one and nothing is left blocked
		assert.Nil(t, got)
		require.ErrorIs(t, err, service.ErrShuttingDown)
		assert.NotEmpty(t, bus.Publish(apiEventOf("A", service.AudienceAll, eventTypeExecutionDelete, struct{}{})))
		_, open := <-subscription.C()
		assert.False(t, open)
		bus.Close()
	})
}

// streamedEnvelopes decodes each event's envelope, and builds the bytes each event of want should have: its id, the
// current time in UTC (constant in a synctest bubble) and its type and payload.
func streamedEnvelopes(t *testing.T, events []StreamEvent, want []streamedEvent) (received []streamedEvent, data, wantData []string) {
	t.Helper()
	for i, ev := range events {
		var env streamEnvelope
		require.NoError(t, json.Unmarshal(ev.Data, &env))
		received = append(received, streamedEvent{Type: ev.Type, Event: string(env.Event)})
		data = append(data, string(ev.Data))
		if i < len(want) {
			wantData = append(wantData, `{"eventId":"`+ev.ID+`","eventTime":"`+time.Now().UTC().Format(time.RFC3339Nano)+`","eventType":"`+want[i].Type+`","event":`+want[i].Event+`}`)
		}
	}
	return received, data, wantData
}
