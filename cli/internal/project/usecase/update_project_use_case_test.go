package usecase

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"

	appusecase "github.com/raitonbl/sauron/cli/internal/app/usecase"
	execmodel "github.com/raitonbl/sauron/cli/internal/execution/model"
	execservice "github.com/raitonbl/sauron/cli/internal/execution/service"
	"github.com/raitonbl/sauron/cli/internal/project/model"
	"github.com/raitonbl/sauron/cli/internal/project/service"
	servicemock "github.com/raitonbl/sauron/cli/internal/project/service/mock"
)

func TestUpdateProjectUseCase(t *testing.T) {
	summary := model.Summary{Project: execmodel.Project{Name: "ci", Kind: execmodel.ProjectKindGit, URI: "u", Ref: "v2"}}
	tests := []struct {
		name       string
		ref        string
		wantCall   bool
		err        error
		want       *UpdateProjectResult
		wantKind   appusecase.ErrorKind
		wantCode   string
		wantDetail []appusecase.FieldError
	}{
		{name: "updated", ref: "v2", wantCall: true, want: &Project{Name: "ci", Kind: "git", Tags: []string{}, URI: "u", Ref: "v2"}},
		{name: "no ref", wantKind: appusecase.ErrorKindInvalid, wantCode: appusecase.CodeInvalidRequest, wantDetail: []appusecase.FieldError{invalid("ref", "is required")}},
		{name: "a ref read as an option", ref: "--upload-pack=x", wantKind: appusecase.ErrorKindInvalid, wantCode: appusecase.CodeInvalidRequest, wantDetail: []appusecase.FieldError{invalid("ref", "must not start with -")}},
		{
			name: "a local project has no ref", ref: "v2", wantCall: true, err: service.ErrNotGit,
			wantKind: appusecase.ErrorKindInvalid, wantCode: appusecase.CodeInvalidRequest,
			wantDetail: []appusecase.FieldError{{Field: "ref", Code: codeAttributeNotPatchable, Reason: "a local project has no ref"}},
		},
		{
			name: "a ref without the sub-path", ref: "v2", wantCall: true, err: service.ErrSubPathNotFound,
			wantKind: appusecase.ErrorKindInvalid, wantCode: appusecase.CodeInvalidRequest,
			wantDetail: []appusecase.FieldError{invalid("ref", "the project's sub-path is not a folder at this ref")},
		},
		{name: "unknown", ref: "v2", wantCall: true, err: execservice.ErrProjectNotFound, wantKind: appusecase.ErrorKindNotFound, wantCode: appusecase.CodeNotFound},
		{name: "git fails", ref: "v2", wantCall: true, err: errGitFailed, wantKind: appusecase.ErrorKindInvalid, wantCode: appusecase.CodeGitFailed},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Arrange
			projects := &servicemock.MockBasedProjectService{}
			if tt.wantCall {
				projects.On("UpdateRef", mock.Anything, "ci", tt.ref).Return(summary, tt.err)
			}
			uc := newUpdateProjectUseCase(projects, newTestMask())

			// Act
			got, err := uc.Execute(t.Context(), UpdateProjectRequest{Name: "ci", Ref: tt.ref})

			// Assert
			projects.AssertExpectations(t)
			if tt.wantKind == 0 {
				require.NoError(t, err)
				assert.Equal(t, tt.want, got)
				return
			}
			assert.Nil(t, got)
			refused := requireRefusal(t, err, tt.wantKind)
			assert.Equal(t, tt.wantCode, refused.Code)
			assert.Equal(t, tt.wantDetail, refused.Detail)
		})
	}
}
