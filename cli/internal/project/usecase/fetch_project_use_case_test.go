package usecase

import (
	"errors"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"

	appusecase "github.com/raitonbl/sauron/cli/internal/app/usecase"
	execservice "github.com/raitonbl/sauron/cli/internal/execution/service"
	"github.com/raitonbl/sauron/cli/internal/project/service"
	servicemock "github.com/raitonbl/sauron/cli/internal/project/service/mock"
)

func TestFetchProjectUseCase(t *testing.T) {
	boom := errors.New("boom")
	tests := []struct {
		name     string
		commit   string
		err      error
		want     *FetchProjectResult
		wantKind appusecase.ErrorKind
		wantCode string
		wantMsg  string
		wantErr  error
	}{
		{name: "a Git project", commit: "abc", want: &FetchProjectResult{Commit: "abc"}},
		{name: "a local project: no commit", want: &FetchProjectResult{}},
		{name: "unknown", err: execservice.ErrProjectNotFound, wantKind: appusecase.ErrorKindNotFound, wantCode: appusecase.CodeNotFound},
		{name: "the ref no longer holds the sub-path", err: service.ErrSubPathNotFound, wantKind: appusecase.ErrorKindInvalid, wantCode: appusecase.CodeInvalidRequest},
		{name: "git fails", err: errGitFailed, wantKind: appusecase.ErrorKindInvalid, wantCode: appusecase.CodeGitFailed, wantMsg: "git: fatal: could not read from https://git.example/s3cr3t"},
		{name: "any other failure", err: boom, wantErr: boom},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Arrange
			projects := &servicemock.MockBasedProjectService{}
			projects.On("Fetch", mock.Anything, "ci").Return(tt.commit, tt.err)
			uc := newFetchProjectUseCase(projects)

			// Act
			got, err := uc.Execute(t.Context(), FetchProjectRequest{Name: "ci"})

			// Assert
			switch {
			case tt.wantKind != 0:
				assert.Nil(t, got)
				refused := requireRefusal(t, err, tt.wantKind)
				assert.Equal(t, tt.wantCode, refused.Code)
				if tt.wantMsg != "" {
					assert.Equal(t, tt.wantMsg, refused.Message)
				}
			case tt.wantErr != nil:
				assert.ErrorIs(t, err, tt.wantErr)
			default:
				require.NoError(t, err)
				assert.Equal(t, tt.want, got)
			}
		})
	}
}
