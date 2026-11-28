package usecase

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestCreateExecutionUseCase(t *testing.T) {
	tests := []struct {
		name     string
		req      func(t *testing.T) CreateExecutionRequest
		wantKind ErrorKind
	}{
		{name: "created", req: func(t *testing.T) CreateExecutionRequest { return validCreate(t, "Release check") }},
		{name: "refused", req: func(*testing.T) CreateExecutionRequest { return CreateExecutionRequest{} }, wantKind: ErrorKindInvalid},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Arrange
			r, _ := newTestRegistry(t, blockingLauncher(&launches{}))
			uc := NewCreateExecutionUseCase(r)

			// Act
			got, err := uc.Execute(t.Context(), tt.req(t))

			// Assert
			if tt.wantKind != 0 {
				assert.Nil(t, got)
				var e *Error
				require.ErrorAs(t, err, &e)
				assert.Equal(t, tt.wantKind, e.Kind)
				return
			}
			require.NoError(t, err)
			e, err := r.find(got.ID)
			require.NoError(t, err)
			assert.Equal(t, e.snapshot().ID, got.ID)
			assert.Equal(t, "Release check", got.Name)
		})
	}
}
