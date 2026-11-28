package usecase

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestDeleteExecutionUseCase(t *testing.T) {
	tests := []struct {
		name     string
		finished bool
		wantKind ErrorKind
	}{
		{name: "deleted", finished: true},
		{name: "not finished", wantKind: ErrorKindConflict},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Arrange
			l := &launches{}
			r, _ := newTestRegistry(t, blockingLauncher(l))
			e := createRunning(t, r, l, "Release check")
			if tt.finished {
				e.requestCancel()
				<-e.done
			}
			uc := NewDeleteExecutionUseCase(r)

			// Act
			got, err := uc.Execute(t.Context(), DeleteExecutionRequest{ID: e.view.ID})

			// Assert
			if tt.wantKind != 0 {
				assert.Nil(t, got)
				var refused *Error
				require.ErrorAs(t, err, &refused)
				assert.Equal(t, tt.wantKind, refused.Kind)
				return
			}
			require.NoError(t, err)
			assert.Equal(t, &DeleteExecutionResult{}, got)
			_, err = r.find(e.view.ID)
			assert.Error(t, err)
		})
	}
}
