package usecase

import (
	"context"
	"encoding/json"
	"fmt"
	"time"

	"github.com/alitto/pond/v2"
	"go.uber.org/fx"

	appusecase "github.com/raitonbl/sauron/cli/internal/app/usecase"
	"github.com/raitonbl/sauron/cli/internal/execution/model"
	"github.com/raitonbl/sauron/cli/internal/execution/service"
	"github.com/raitonbl/sauron/cli/pkg/event"
)

// Data is the marshalled envelope {eventId, eventTime, eventType, event}, built per client.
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
	Executions  service.ExecutionService
	AppPondPool pond.Pool `name:"appPondPool"`
}

// An unknown executionId is refused as invalid, not as not found: the id is a query value, not the path.
func newSubscribeEventsUseCase(in subscribeEventsUseCaseParams) appusecase.UseCase[SubscribeEventsRequest, *SubscribeEventsResult] {
	return appusecase.NewUseCase(
		func(ctx context.Context, req SubscribeEventsRequest) (*SubscribeEventsResult, error) {
			if req.ExecutionID != "" {
				if _, err := in.Executions.Get(req.ExecutionID); err != nil {
					return nil, invalidRequest("the stream cannot be opened",
						[]appusecase.FieldError{{Field: "executionId", Code: appusecase.CodeNotFound, Reason: "no such execution"}}, nil)
				}
			}
			sub, err := startEventStream(ctx, in.AppPondPool.Go, in.Executions.Subscribe(req.LastEventID, audienceFilter(req.ExecutionID)))
			if err != nil {
				return nil, executionErrorOf("", err)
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

// Runs while the bus publishes: it must not block, lock or publish.
func audienceFilter(executionID string) func(model.APIEvent) bool {
	return func(e model.APIEvent) bool {
		if executionID == "" {
			return e.Audience == model.AudienceAll || e.Audience == model.AudienceOverview
		}
		return e.ExecutionID == executionID &&
			(e.Audience == model.AudienceAll || e.Audience == model.AudienceExecution)
	}
}

// Always true: the stream drops no event.
func streamEventOf(env event.Envelope[model.APIEvent]) (StreamEvent, bool) {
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

// Runs the stage on sub until it closes, Close is called or ctx ends. A refused stage is
// refused only while the graph stops: sub is closed and the server is shutting down.
func startEventStream(ctx context.Context, submit func(task func()) error, sub *event.Subscription[model.APIEvent]) (*EventSubscription, error) {
	ctx, cancel := context.WithCancel(ctx)
	closeAll := func() { sub.Close(); cancel() }
	events, err := event.Pipe(ctx, submit, sub.C(), streamEventOf)
	if err != nil {
		closeAll()
		return nil, service.ErrShuttingDown
	}
	return &EventSubscription{Events: events, Close: closeAll}, nil
}
