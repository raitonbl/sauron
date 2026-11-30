package usecase

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/raitonbl/sauron/cli/internal/service"
	servicemock "github.com/raitonbl/sauron/cli/internal/service/mock"
)

func TestDeleteExecutionUseCase(t *testing.T) {
	tests := []struct {
		name       string
		removeErr  error
		want       *DeleteExecutionResult
		wantKind   ErrorKind
		wantCode   string
		wantReason string
	}{
		{name: "deleted", want: &DeleteExecutionResult{}},
		{name: "unknown", removeErr: service.ErrExecutionNotFound, wantKind: ErrorKindNotFound, wantCode: CodeNotFound, wantReason: "no such execution"},
		{name: "not finished", removeErr: service.ErrExecutionNotFinished, wantKind: ErrorKindConflict, wantCode: CodeNotFinished, wantReason: "the execution has not finished"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Arrange
			executions := &servicemock.MockBasedExecutionService{}
			executions.On("Remove", testExecutionID).Return(tt.removeErr).Once()
			uc := newDeleteExecutionUseCase(executions)

			// Act
			got, err := uc.Execute(t.Context(), DeleteExecutionRequest{ID: testExecutionID})

			// Assert
			executions.AssertExpectations(t)
			assert.Equal(t, tt.want, got)
			if tt.wantKind != 0 {
				var e *Error
				require.ErrorAs(t, err, &e)
				assert.Equal(t, tt.wantKind, e.Kind)
				assert.Equal(t, tt.wantCode, e.Code)
				assert.Equal(t, tt.wantReason, e.Reason)
				return
			}
			require.NoError(t, err)
		})
	}
}
