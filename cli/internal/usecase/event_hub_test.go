package usecase

import (
	"encoding/json"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

type testPayload struct {
	N int `json:"n"`
}

// queued drains what the channel holds now, without waiting, and reports whether it is still open.
func queued(ch <-chan StreamEvent) ([]StreamEvent, bool) {
	var got []StreamEvent
	for {
		select {
		case e, ok := <-ch:
			if !ok {
				return got, false
			}
			got = append(got, e)
		default:
			return got, true
		}
	}
}

func ids(events []StreamEvent) []string {
	out := make([]string, 0, len(events))
	for _, e := range events {
		out = append(out, e.ID)
	}
	return out
}

func publishN(h *eventHub, executionID string, n int) []string {
	out := make([]string, 0, n)
	for i := range n {
		out = append(out, h.publish(executionID, audienceAll, EventTypeExecutionStateChange, testPayload{N: i}))
	}
	return out
}

func TestEventHubPublishDelivery(t *testing.T) {
	// Arrange
	h := newEventHub()
	all := h.subscribe("", "")
	a := h.subscribe("", "A")
	b := h.subscribe("", "B")

	// Act
	toAll := h.publish("A", audienceAll, EventTypeExecutionCreate, testPayload{N: 1})
	toOverview := h.publish("A", audienceOverview, EventTypeExecutionAttributeValueChange, testPayload{N: 2})
	toExecution := h.publish("A", audienceExecution, EventTypeScenarioStateChange, testPayload{N: 3})

	// Assert
	tests := []struct {
		name string
		sub  *EventSubscription
		want []string
	}{
		{"without executionId", all, []string{toAll, toOverview}},
		{"with the execution's id", a, []string{toAll, toExecution}},
		{"with another execution's id", b, []string{}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, open := queued(tt.sub.Events)
			assert.True(t, open)
			assert.Equal(t, tt.want, ids(got))
			for _, e := range got {
				var env struct {
					EventID   string          `json:"eventId"`
					EventTime string          `json:"eventTime"`
					EventType string          `json:"eventType"`
					Event     json.RawMessage `json:"event"`
				}
				require.NoError(t, json.Unmarshal(e.Data, &env))
				assert.Equal(t, e.ID, env.EventID)
				assert.Equal(t, e.Type, env.EventType)
				assert.True(t, strings.HasSuffix(env.EventTime, "Z"), env.EventTime)
				assert.NotEmpty(t, env.Event)
			}
		})
	}
}

func TestEventHubIDsAreMonotonic(t *testing.T) {
	// Arrange
	t0 := time.Date(2026, 11, 28, 12, 0, 0, 0, time.UTC)
	clock := []time.Time{t0, t0.Add(-time.Hour), t0, t0, t0}
	h := newEventHub()
	h.now = func() time.Time {
		next := clock[0]
		clock = clock[1:]
		return next
	}

	// Act
	got := publishN(h, "A", 5)

	// Assert
	for i := 1; i < len(got); i++ {
		assert.Less(t, got[i-1], got[i])
	}
}

func TestEventHubSubscribeReplay(t *testing.T) {
	tests := []struct {
		name string
		// arrange publishes and returns the subscription's lastEventID and executionID, and the ids expected queued
		arrange   func(h *eventHub) (lastEventID, executionID string, want []string)
		wantReset bool
	}{
		{
			name: "no id: live only",
			arrange: func(h *eventHub) (string, string, []string) {
				publishN(h, "A", 3)
				return "", "", nil
			},
		},
		{
			name: "id in the ring",
			arrange: func(h *eventHub) (string, string, []string) {
				published := publishN(h, "A", 5)
				return published[1], "", published[2:]
			},
		},
		{
			name: "filtered by executionId",
			arrange: func(h *eventHub) (string, string, []string) {
				first := h.publish("A", audienceAll, EventTypeExecutionCreate, testPayload{})
				publishN(h, "B", 1)
				return first, "A", publishN(h, "A", 2)
			},
		},
		{
			name: "replay larger than the buffer",
			arrange: func(h *eventHub) (string, string, []string) {
				published := publishN(h, "A", 1000)
				return published[0], "", published[1:]
			},
		},
		{
			name: "id older than the ring",
			arrange: func(h *eventHub) (string, string, []string) {
				published := publishN(h, "A", eventRingSize+10)
				return published[0], "", nil
			},
			wantReset: true,
		},
		{
			name: "unknown id",
			arrange: func(h *eventHub) (string, string, []string) {
				publishN(h, "A", 3)
				return "nope", "", nil
			},
			wantReset: true,
		},
		{
			name: "last id",
			arrange: func(h *eventHub) (string, string, []string) {
				publishN(h, "A", 3)
				return h.lastEventID(), "", nil
			},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Arrange
			h := newEventHub()
			lastEventID, executionID, want := tt.arrange(h)

			// Act
			sub := h.subscribe(lastEventID, executionID)
			got, open := queued(sub.Events)

			// Assert
			require.True(t, open)
			if tt.wantReset {
				require.Len(t, got, 1)
				assert.Equal(t, EventTypeStreamReset, got[0].Type)
				assert.Equal(t, h.lastEventID(), got[0].ID)
				var env struct {
					Event json.RawMessage `json:"event"`
				}
				require.NoError(t, json.Unmarshal(got[0].Data, &env))
				assert.JSONEq(t, `{}`, string(env.Event))
			} else {
				assert.Equal(t, append([]string{}, want...), ids(got))
			}
			live := h.publish(executionID, audienceAll, EventTypeExecutionCreate, testPayload{})
			got, open = queued(sub.Events)
			assert.True(t, open)
			assert.Equal(t, []string{live}, ids(got))
		})
	}
}

func TestEventHubResetWithoutEventsHasANewID(t *testing.T) {
	// Arrange
	h := newEventHub()

	// Act
	got, open := queued(h.subscribe("nope", "").Events)

	// Assert
	assert.True(t, open)
	require.Len(t, got, 1)
	assert.Equal(t, EventTypeStreamReset, got[0].Type)
	assert.NotEmpty(t, got[0].ID)
	assert.Empty(t, h.lastEventID())
}

func TestEventHubPublishDropsASlowSubscriber(t *testing.T) {
	// Arrange
	h := newEventHub()
	slow := h.subscribe("", "")
	reader := h.subscribe("", "")
	var read []StreamEvent

	// Act
	for i := range subscriberBufferSize + 1 {
		h.publish("A", audienceAll, EventTypeExecutionStateChange, testPayload{N: i})
		got, _ := queued(reader.Events)
		read = append(read, got...)
	}

	// Assert
	drained, open := queued(slow.Events)
	assert.Len(t, drained, subscriberBufferSize)
	assert.False(t, open)
	assert.Len(t, read, subscriberBufferSize+1)
	live := h.publish("A", audienceAll, EventTypeExecutionStateChange, testPayload{})
	got, open := queued(reader.Events)
	assert.True(t, open)
	assert.Equal(t, []string{live}, ids(got))
}

func TestEventHubClose(t *testing.T) {
	// Arrange
	h := newEventHub()
	first := h.subscribe("", "")
	second := h.subscribe("", "A")
	closedEarly := h.subscribe("", "")
	closedEarly.Close()

	// Act
	h.close()

	// Assert
	for _, sub := range []*EventSubscription{first, second, closedEarly} {
		_, open := queued(sub.Events)
		assert.False(t, open)
	}
	_, open := queued(h.subscribe("", "").Events)
	assert.False(t, open)
	assert.NotPanics(t, func() {
		first.Close()
		first.Close()
		h.close()
	})
	var id string
	assert.NotPanics(t, func() { id = h.publish("A", audienceAll, EventTypeExecutionCreate, testPayload{}) })
	assert.NotEmpty(t, id)
}

func TestEventHubLastEventID(t *testing.T) {
	// Arrange
	h := newEventHub()
	before := h.lastEventID()

	// Act
	id := h.publish("A", audienceAll, EventTypeExecutionCreate, testPayload{})

	// Assert
	assert.Empty(t, before)
	assert.Equal(t, id, h.lastEventID())
}
