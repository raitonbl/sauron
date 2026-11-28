package usecase

import "context"

type SubscribeEventsRequest struct {
	LastEventID, ExecutionID string
}

type SubscribeEventsResult = EventSubscription

// NewSubscribeEventsUseCase refuses an unknown executionId as a bad request: the id is a query value, not the path.
func NewSubscribeEventsUseCase(registry *executionRegistry, hub *eventHub) UseCase[SubscribeEventsRequest, *SubscribeEventsResult] {
	return UseCaseFunc[SubscribeEventsRequest, *SubscribeEventsResult](
		func(_ context.Context, req SubscribeEventsRequest) (*SubscribeEventsResult, error) {
			if req.ExecutionID != "" {
				if _, err := registry.find(req.ExecutionID); err != nil {
					return nil, invalidRequest("the stream cannot be opened",
						[]FieldError{{Field: "executionId", Code: CodeNotFound, Reason: "no such execution"}}, nil)
				}
			}
			return hub.subscribe(req.LastEventID, req.ExecutionID), nil
		})
}
