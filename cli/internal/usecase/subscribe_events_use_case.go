package usecase

import "context"

type SubscribeEventsRequest struct {
	LastEventID, ExecutionID string
}

type SubscribeEventsResult = EventSubscription

type subscribeEventsUseCase struct {
	registry *executionRegistry
	hub      *eventHub
}

func NewSubscribeEventsUseCase(registry *executionRegistry, hub *eventHub) UseCase[SubscribeEventsRequest, *SubscribeEventsResult] {
	return &subscribeEventsUseCase{registry: registry, hub: hub}
}

// Execute refuses an unknown executionId as a bad request: the id is a query value, not the path.
func (u *subscribeEventsUseCase) Execute(_ context.Context, req SubscribeEventsRequest) (*SubscribeEventsResult, error) {
	if req.ExecutionID != "" {
		if _, err := u.registry.find(req.ExecutionID); err != nil {
			return nil, invalidRequest("the stream cannot be opened",
				[]FieldError{{Field: "executionId", Code: CodeNotFound, Reason: "no such execution"}}, nil)
		}
	}
	return u.hub.subscribe(req.LastEventID, req.ExecutionID), nil
}
