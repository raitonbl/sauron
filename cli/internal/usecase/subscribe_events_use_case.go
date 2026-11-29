package usecase

import (
	"context"
	"encoding/json"
	"fmt"
	"time"

	"github.com/raitonbl/sauron/cli/internal/event"
	"github.com/raitonbl/sauron/cli/internal/service"
)

// StreamEvent's Data is the marshalled envelope {eventId, eventTime, eventType, event}, built per client.
type StreamEvent struct {
	ID   string
	Type string
	Data []byte
}

type EventSubscription struct {
	Events <-chan StreamEvent // closed when the subscriber is dropped, closed by Close, or the bus stops
	Close  func()             // idempotent: closes the subscription and ends the stage
}

type SubscribeEventsRequest struct {
	LastEventID, ExecutionID string
}

type SubscribeEventsResult = EventSubscription

// NewSubscribeEventsUseCase refuses an unknown executionId as a bad request: the id is a query value, not the path.
func NewSubscribeEventsUseCase(registry *executionRegistry, bus *event.Bus[service.APIEvent]) UseCase[SubscribeEventsRequest, *SubscribeEventsResult] {
	return UseCaseFunc[SubscribeEventsRequest, *SubscribeEventsResult](
		func(ctx context.Context, req SubscribeEventsRequest) (*SubscribeEventsResult, error) {
			if req.ExecutionID != "" {
				if _, err := registry.find(req.ExecutionID); err != nil {
					return nil, invalidRequest("the stream cannot be opened",
						[]FieldError{{Field: "executionId", Code: CodeNotFound, Reason: "no such execution"}}, nil)
				}
			}
			return subscribe(ctx, bus, req.LastEventID, req.ExecutionID), nil
		})
}

type streamEnvelope struct {
	EventID   string          `json:"eventId"`
	EventTime time.Time       `json:"eventTime"`
	EventType string          `json:"eventType"`
	Event     json.RawMessage `json:"event"`
}

// acceptFor runs while the bus publishes: it must not block, lock or publish.
func acceptFor(executionID string) func(service.APIEvent) bool {
	return func(e service.APIEvent) bool {
		if executionID == "" {
			return e.Audience == service.AudienceAll || e.Audience == service.AudienceOverview
		}
		return e.ExecutionID == executionID &&
			(e.Audience == service.AudienceAll || e.Audience == service.AudienceExecution)
	}
}

// streamEventOf wraps the payload, already encoded, in the envelope; it keeps every event.
func streamEventOf(env event.Envelope[service.APIEvent]) (StreamEvent, bool) {
	eventType, payload := env.Event.Type, json.RawMessage(env.Event.Data)
	if env.Reset {
		eventType, payload = EventTypeStreamReset, json.RawMessage(`{}`)
	}
	data, err := json.Marshal(streamEnvelope{EventID: env.ID, EventTime: env.At.UTC(), EventType: eventType, Event: payload})
	if err != nil {
		panic(fmt.Sprintf("stream event: marshal %s: %v", eventType, err))
	}
	return StreamEvent{ID: env.ID, Type: eventType, Data: data}, true
}

func subscribe(ctx context.Context, bus *event.Bus[service.APIEvent], lastEventID, executionID string) *EventSubscription {
	sub := bus.Subscribe(lastEventID, event.WithFilter(acceptFor(executionID)))
	ctx, cancel := context.WithCancel(ctx)
	return &EventSubscription{
		Events: event.Pipe(ctx, sub.C(), streamEventOf),
		Close:  func() { sub.Close(); cancel() },
	}
}
