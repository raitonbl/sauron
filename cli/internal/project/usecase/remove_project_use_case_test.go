package usecase

import (
	"errors"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	appusecase "github.com/raitonbl/sauron/cli/internal/app/usecase"
	execservice "github.com/raitonbl/sauron/cli/internal/execution/service"
	servicemock "github.com/raitonbl/sauron/cli/internal/project/service/mock"
)

func TestRemoveProjectUseCase(t *testing.T) {
	boom := errors.New("boom")
	tests := []struct {
		name     string
		err      error
		wantKind appusecase.ErrorKind
		wantCode string
		wantErr  error
	}{
		{name: "removed"},
		{name: "unknown", err: execservice.ErrProjectNotFound, wantKind: appusecase.ErrorKindNotFound, wantCode: appusecase.CodeNotFound},
		{name: "an execution runs", err: execservice.ErrProjectRunning, wantKind: appusecase.ErrorKindConflict, wantCode: appusecase.CodeProjectRunning},
		{name: "the server is stopping", err: execservice.ErrShuttingDown, wantKind: appusecase.ErrorKindUnavailable, wantCode: appusecase.CodeShuttingDown},
		{name: "any other failure", err: boom, wantErr: boom},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Arrange
			projects := &servicemock.MockBasedProjectService{}
			projects.On("Remove", t.Context(), "alpha").Return(tt.err)
			uc := newRemoveProjectUseCase(projects)

			// Act
			got, err := uc.Execute(t.Context(), RemoveProjectRequest{Name: "alpha"})

			// Assert
			switch {
			case tt.wantKind != 0:
				assert.Nil(t, got)
				refused := requireRefusal(t, err, tt.wantKind)
				assert.Equal(t, tt.wantCode, refused.Code)
			case tt.wantErr != nil:
				assert.Nil(t, got)
				assert.ErrorIs(t, err, tt.wantErr)
			default:
				require.NoError(t, err)
				assert.Equal(t, &RemoveProjectResult{}, got)
			}
		})
	}
}
