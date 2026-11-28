package usecase

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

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
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Arrange
			r, l := startedRegistry(t)
			e := createRunning(t, r, l, "First")
			uc := NewSubscribeEventsUseCase(r, r.hub)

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
