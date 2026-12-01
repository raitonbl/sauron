package usecase

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/raitonbl/sauron/cli/internal/service"
	servicemock "github.com/raitonbl/sauron/cli/internal/service/mock"
)

func TestCancelExecutionUseCase(t *testing.T) {
	snapshot := func(state service.ExecutionState) service.ExecutionSnapshot {
		return service.ExecutionSnapshot{
			ID: testExecutionID, Name: "Release check", Path: "/home/dev/features", ReportDirectory: "/home/dev/report",
			MaximumConcurrency: 1, State: state, CreationDate: testNow, StartDate: testNow,
		}
	}
	none := service.ExecutionSnapshot{}
	cancelling := executionOf(snapshot(service.ExecutionStateCancelling))
	tests := []struct {
		name        string
		state       ExecutionState
		setup       func(executions *servicemock.MockBasedExecutionService)
		neverCalled []string
		want        *CancelExecutionResult
		wantKind    ErrorKind
		wantCode    string
		wantReason  string
		wantDetail  []FieldError
	}{
		{
			name:  "unknown id",
			state: service.ExecutionStateCancelling,
			setup: func(executions *servicemock.MockBasedExecutionService) {
				executions.On("Get", testExecutionID).Return(none, service.ErrExecutionNotFound).Once()
			},
			neverCalled: []string{"Cancel"},
			wantKind:    ErrorKindNotFound,
			wantCode:    CodeNotFound,
			wantReason:  "no such execution",
		},
		{
			name:  "a state other than CANCELLING",
			state: service.ExecutionStateComplete,
			setup: func(executions *servicemock.MockBasedExecutionService) {
				executions.On("Get", testExecutionID).Return(snapshot(service.ExecutionStateRunning), nil).Once()
			},
			neverCalled: []string{"Cancel"},
			wantKind:    ErrorKindInvalid,
			wantCode:    CodeInvalidRequest,
			wantReason:  "the execution cannot be changed",
			wantDetail:  []FieldError{{Field: "state", Code: CodeInvalidStateTransition, Reason: "only CANCELLING can be set"}},
		},
		{
			name:  "running",
			state: service.ExecutionStateCancelling,
			setup: func(executions *servicemock.MockBasedExecutionService) {
				executions.On("Get", testExecutionID).Return(snapshot(service.ExecutionStateRunning), nil).Once()
				executions.On("Cancel", testExecutionID).Return(snapshot(service.ExecutionStateCancelling), nil).Once()
			},
			want: &cancelling,
		},
		{
			name:  "finished",
			state: service.ExecutionStateCancelling,
			setup: func(executions *servicemock.MockBasedExecutionService) {
				executions.On("Get", testExecutionID).Return(snapshot(service.ExecutionStateComplete), nil).Once()
				executions.On("Cancel", testExecutionID).Return(none, service.ErrExecutionAlreadyFinished).Once()
			},
			wantKind:   ErrorKindConflict,
			wantCode:   CodeAlreadyFinished,
			wantReason: "the execution has finished",
		},
		{
			name:  "removed meanwhile",
			state: service.ExecutionStateCancelling,
			setup: func(executions *servicemock.MockBasedExecutionService) {
				executions.On("Get", testExecutionID).Return(snapshot(service.ExecutionStateRunning), nil).Once()
				executions.On("Cancel", testExecutionID).Return(none, service.ErrExecutionNotFound).Once()
			},
			wantKind:   ErrorKindNotFound,
			wantCode:   CodeNotFound,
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
				var e *Error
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
