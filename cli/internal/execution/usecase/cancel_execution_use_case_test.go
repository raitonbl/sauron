package usecase

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	appusecase "github.com/raitonbl/sauron/cli/internal/app/usecase"
	"github.com/raitonbl/sauron/cli/internal/execution/model"
	"github.com/raitonbl/sauron/cli/internal/execution/service"
	servicemock "github.com/raitonbl/sauron/cli/internal/execution/service/mock"
)

func TestCancelExecutionUseCase(t *testing.T) {
	snapshot := func(state model.ExecutionState) model.ExecutionSnapshot {
		return model.ExecutionSnapshot{
			ID: testExecutionID, Name: "Release check", Path: "/home/dev/features", ReportDirectory: "/home/dev/report",
			MaximumConcurrency: 1, State: state, CreationDate: testNow, StartDate: testNow,
		}
	}
	none := model.ExecutionSnapshot{}
	cancelling := NewExecution(snapshot(model.ExecutionStateCancelling))
	tests := []struct {
		name        string
		state       ExecutionState
		setup       func(executions *servicemock.MockBasedExecutionService)
		neverCalled []string
		want        *CancelExecutionResult
		wantKind    appusecase.ErrorKind
		wantCode    string
		wantReason  string
		wantDetail  []appusecase.FieldError
	}{
		{
			name:  "unknown id",
			state: model.ExecutionStateCancelling,
			setup: func(executions *servicemock.MockBasedExecutionService) {
				executions.On("Get", testExecutionID).Return(none, service.ErrExecutionNotFound).Once()
			},
			neverCalled: []string{"Cancel"},
			wantKind:    appusecase.ErrorKindNotFound,
			wantCode:    appusecase.CodeNotFound,
			wantReason:  "no such execution",
		},
		{
			name:  "a state other than CANCELLING",
			state: model.ExecutionStateComplete,
			setup: func(executions *servicemock.MockBasedExecutionService) {
				executions.On("Get", testExecutionID).Return(snapshot(model.ExecutionStateRunning), nil).Once()
			},
			neverCalled: []string{"Cancel"},
			wantKind:    appusecase.ErrorKindInvalid,
			wantCode:    appusecase.CodeInvalidRequest,
			wantReason:  "the execution cannot be changed",
			wantDetail:  []appusecase.FieldError{{Field: "state", Code: appusecase.CodeInvalidStateTransition, Reason: "only CANCELLING can be set"}},
		},
		{
			name:  "running",
			state: model.ExecutionStateCancelling,
			setup: func(executions *servicemock.MockBasedExecutionService) {
				executions.On("Get", testExecutionID).Return(snapshot(model.ExecutionStateRunning), nil).Once()
				executions.On("Cancel", testExecutionID).Return(snapshot(model.ExecutionStateCancelling), nil).Once()
			},
			want: &cancelling,
		},
		{
			name:  "finished",
			state: model.ExecutionStateCancelling,
			setup: func(executions *servicemock.MockBasedExecutionService) {
				executions.On("Get", testExecutionID).Return(snapshot(model.ExecutionStateComplete), nil).Once()
				executions.On("Cancel", testExecutionID).Return(none, service.ErrExecutionAlreadyFinished).Once()
			},
			wantKind:   appusecase.ErrorKindConflict,
			wantCode:   appusecase.CodeAlreadyFinished,
			wantReason: "the execution has finished",
		},
		{
			name:  "removed meanwhile",
			state: model.ExecutionStateCancelling,
			setup: func(executions *servicemock.MockBasedExecutionService) {
				executions.On("Get", testExecutionID).Return(snapshot(model.ExecutionStateRunning), nil).Once()
				executions.On("Cancel", testExecutionID).Return(none, service.ErrExecutionNotFound).Once()
			},
			wantKind:   appusecase.ErrorKindNotFound,
			wantCode:   appusecase.CodeNotFound,
			wantReason: "no such execution",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Arrange
			executions := &servicemock.MockBasedExecutionService{}
			tt.setup(executions)
			uc := newCancelExecutionUseCase(executions)

			// Act
			got, err := uc.Execute(t.Context(), CancelExecutionRequest{ID: testExecutionID, State: tt.state})

			// Assert
			executions.AssertExpectations(t)
			for _, method := range tt.neverCalled {
				executions.AssertNotCalled(t, method, testExecutionID)
			}
			assert.Equal(t, tt.want, got)
			if tt.wantKind != 0 {
				var e *appusecase.Error
				require.ErrorAs(t, err, &e)
				assert.Equal(t, tt.wantKind, e.Kind)
				assert.Equal(t, tt.wantCode, e.Code)
				assert.Equal(t, tt.wantReason, e.Reason)
				assert.Equal(t, tt.wantDetail, e.Detail)
				return
			}
			require.NoError(t, err)
		})
	}
}
