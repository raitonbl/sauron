package usecase

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/raitonbl/sauron/cli/internal/service"
)

func TestCancelExecutionUseCase(t *testing.T) {
	tests := []struct {
		name     string
		known    bool
		wantKind ErrorKind
	}{
		{name: "cancelled", known: true},
		{name: "unknown", wantKind: ErrorKindNotFound},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Arrange
			l := &launches{}
			r, _ := newTestRegistry(t, blockingLauncher(l))
			id := "01ARZ3NDEKTSV4RRFFQ69G5FAV"
			if tt.known {
				id = createRunning(t, r, l, "Release check").view.ID
			}
			uc := NewCancelExecutionUseCase(r)

			// Act
			got, err := uc.Execute(t.Context(), CancelExecutionRequest{ID: id, State: service.StateCancelling})

			// Assert
			if tt.wantKind != 0 {
				assert.Nil(t, got)
				var e *Error
				require.ErrorAs(t, err, &e)
				assert.Equal(t, tt.wantKind, e.Kind)
				return
			}
			require.NoError(t, err)
			assert.Equal(t, id, got.ID)
			assert.Equal(t, service.StateCancelling, got.State)
		})
	}
}
