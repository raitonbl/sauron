package usecase

import (
	"context"
	"encoding/json"
	"fmt"
	"time"

	"github.com/alitto/pond/v2"
	"go.uber.org/fx"

	"github.com/raitonbl/sauron/cli/internal/service"
	"github.com/raitonbl/sauron/cli/pkg/event"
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

type subscribeEventsUseCaseParams struct {
	fx.In
	Executions service.ExecutionService
	Global     pond.Pool `name:"global"`
}

// newSubscribeEventsUseCase refuses an unknown executionId as a bad request: the id is a query value, not the path.
// Each stream's stage is a task of global.
func newSubscribeEventsUseCase(in subscribeEventsUseCaseParams) UseCase[SubscribeEventsRequest, *SubscribeEventsResult] {
	return useCaseFunc[SubscribeEventsRequest, *SubscribeEventsResult](
		func(ctx context.Context, req SubscribeEventsRequest) (*SubscribeEventsResult, error) {
			if req.ExecutionID != "" {
				if _, err := in.Executions.Get(req.ExecutionID); err != nil {
					return nil, invalidRequest("the stream cannot be opened",
						[]FieldError{{Field: "executionId", Code: CodeNotFound, Reason: "no such execution"}}, nil)
				}
			}
			sub, err := streamOf(ctx, in.Global.Go, in.Executions.Subscribe(req.LastEventID, acceptFor(req.ExecutionID)))
			if err != nil {
				return nil, schedulerError("", err)
			}
			return sub, nil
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
		eventType, payload = eventTypeStreamReset, json.RawMessage(`{}`)
	}
	data, err := json.Marshal(streamEnvelope{EventID: env.ID, EventTime: env.At.UTC(), EventType: eventType, Event: payload})
	if err != nil {
		panic(fmt.Sprintf("stream event: marshal %s: %v", eventType, err))
	}
	return StreamEvent{ID: env.ID, Type: eventType, Data: data}, true
}

// streamOf runs the stage on sub until it closes, Close is called or ctx ends. A refused stage is
// refused only while the graph stops: sub is closed and the server is shutting down.
func streamOf(ctx context.Context, submit func(task func()) error, sub *event.Subscription[service.APIEvent]) (*EventSubscription, error) {
	ctx, cancel := context.WithCancel(ctx)
	closeAll := func() { sub.Close(); cancel() }
	events, err := event.Pipe(ctx, submit, sub.C(), streamEventOf)
	if err != nil {
		closeAll()
		return nil, service.ErrShuttingDown
	}
	return &EventSubscription{Events: events, Close: closeAll}, nil
}
