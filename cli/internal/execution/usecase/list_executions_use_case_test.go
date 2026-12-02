package usecase

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	appusecase "github.com/raitonbl/sauron/cli/internal/app/usecase"
	"github.com/raitonbl/sauron/cli/internal/execution/model"
	servicemock "github.com/raitonbl/sauron/cli/internal/execution/service/mock"
)

const (
	idleName        = "Idle"
	testListEventID = "01JDZ8LLLLLLLLLLLLLLLLLLLL"
)

func TestListExecutionsUseCase(t *testing.T) {
	snapshot := func(id, name, project string, state model.ExecutionState) model.ExecutionSnapshot {
		s := viewedSnapshot("/home/dev/reports/" + name)
		s.ID, s.Name, s.Project, s.State, s.EventID = id, name, project, state, testListEventID
		return s
	}
	three := []model.ExecutionSnapshot{
		snapshot("01JDZ8AAAAAAAAAAAAAAAAAAAA", "First", "smoke", model.ExecutionStateRunning),
		snapshot("01JDZ8BBBBBBBBBBBBBBBBBBBB", "Second", "release", model.ExecutionStateRunning),
		snapshot("01JDZ8CCCCCCCCCCCCCCCCCCCC", idleName, "smoke", model.ExecutionStateStarting),
	}
	lists := func(all []model.ExecutionSnapshot) func(*servicemock.MockBasedExecutionService) {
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
		wantKind  appusecase.ErrorKind
	}{
		{name: "no filter", setup: lists(three), wantNames: []string{"First", "Second", idleName}, wantTotal: 3},
		{name: "running", setup: lists(three), req: ListExecutionsRequest{State: []model.ExecutionState{model.ExecutionStateRunning}}, wantNames: []string{"First", "Second"}, wantTotal: 2},
		{name: "running or starting", setup: lists(three), req: ListExecutionsRequest{State: []model.ExecutionState{model.ExecutionStateRunning, model.ExecutionStateStarting}}, wantNames: []string{"First", "Second", idleName}, wantTotal: 3},
		{name: "one project", setup: lists(three), req: ListExecutionsRequest{Project: "smoke"}, wantNames: []string{"First", idleName}, wantTotal: 2},
		{name: "one project's running", setup: lists(three), req: ListExecutionsRequest{Project: "smoke", State: []model.ExecutionState{model.ExecutionStateRunning}}, wantNames: []string{"First"}, wantTotal: 1},
		{name: "offset and limit", setup: lists(three), req: ListExecutionsRequest{PageRequest: appusecase.PageRequest{Offset: 1, Limit: 1}}, wantNames: []string{"Second"}, wantTotal: 3},
		{name: "not a state", setup: func(*servicemock.MockBasedExecutionService) {}, req: ListExecutionsRequest{State: []model.ExecutionState{model.ExecutionStateRunning, "NOPE"}}, wantKind: appusecase.ErrorKindInvalid},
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
				assert.Equal(t, []appusecase.FieldError{{Field: "state", Code: appusecase.CodeInvalidRequest, Reason: "not a state"}}, refused.Detail)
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
