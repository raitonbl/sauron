package usecase

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/raitonbl/sauron/cli/internal/service"
	servicemock "github.com/raitonbl/sauron/cli/internal/service/mock"
)

const (
	idleName        = "Idle"
	testListEventID = "01JDZ8LLLLLLLLLLLLLLLLLLLL"
)

func TestListExecutionsUseCase(t *testing.T) {
	snapshot := func(id, name string, state service.ExecutionState) service.ExecutionSnapshot {
		s := viewedSnapshot("/home/dev/reports/" + name)
		s.ID, s.Name, s.State, s.EventID = id, name, state, testListEventID
		return s
	}
	three := []service.ExecutionSnapshot{
		snapshot("01JDZ8AAAAAAAAAAAAAAAAAAAA", "First", service.ExecutionStateRunning),
		snapshot("01JDZ8BBBBBBBBBBBBBBBBBBBB", "Second", service.ExecutionStateRunning),
		snapshot("01JDZ8CCCCCCCCCCCCCCCCCCCC", idleName, service.ExecutionStateStarting),
	}
	lists := func(all []service.ExecutionSnapshot) func(*servicemock.MockBasedExecutionService) {
		return func(executions *servicemock.MockBasedExecutionService) {
			executions.On("List").Return(all, testListEventID).Once()
		}
	}
	tests := []struct {
		name      string
		setup     func(executions *servicemock.MockBasedExecutionService)
		req       ListExecutionsRequest
		wantNames []string
		wantTotal int
		wantKind  ErrorKind
	}{
		{name: "no filter", setup: lists(three), wantNames: []string{"First", "Second", idleName}, wantTotal: 3},
		{name: "running", setup: lists(three), req: ListExecutionsRequest{State: service.ExecutionStateRunning}, wantNames: []string{"First", "Second"}, wantTotal: 2},
		{name: "offset and limit", setup: lists(three), req: ListExecutionsRequest{PageRequest: PageRequest{Offset: 1, Limit: 1}}, wantNames: []string{"Second"}, wantTotal: 3},
		{name: "not a state", setup: func(*servicemock.MockBasedExecutionService) {}, req: ListExecutionsRequest{State: "NOPE"}, wantKind: ErrorKindInvalid},
		{name: "empty", setup: lists(nil), wantNames: []string{}, wantTotal: 0},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Arrange
			executions := &servicemock.MockBasedExecutionService{}
			tt.setup(executions)
			uc := newListExecutionsUseCase(executions)

			// Act
			got, err := uc.Execute(t.Context(), tt.req)

			// Assert
			executions.AssertExpectations(t)
			if tt.wantKind != 0 {
				assert.Nil(t, got)
				refused := requireRefusal(t, err, tt.wantKind)
				assert.Equal(t, []FieldError{{Field: "state", Code: CodeInvalidRequest, Reason: "not a state"}}, refused.Detail)
				executions.AssertNotCalled(t, "List")
				return
			}
			require.NoError(t, err)
			require.NotNil(t, got.Items)
			names, ids := []string{}, []string{}
			for _, e := range got.Items {
				names, ids = append(names, e.Name), append(ids, e.ID)
			}
			assert.Equal(t, tt.wantNames, names)
			assert.IsIncreasing(t, ids)
			assert.Equal(t, tt.wantTotal, got.Total)
			assert.Equal(t, testListEventID, got.EventID)
		})
	}
}
