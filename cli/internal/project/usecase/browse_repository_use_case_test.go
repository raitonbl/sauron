package usecase

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"

	appusecase "github.com/raitonbl/sauron/cli/internal/app/usecase"
	"github.com/raitonbl/sauron/cli/internal/project/model"
	servicemock "github.com/raitonbl/sauron/cli/internal/project/service/mock"
)

func TestBrowseRepositoryUseCase(t *testing.T) {
	tree := model.Tree{Commit: "abc", Folders: []model.Folder{
		{Path: "", NumberOfFeatures: 1},
		{Path: "features", NumberOfFeatures: 2, Index: true, Name: "F", Description: "d", Tags: []string{"smoke"}},
	}}
	tests := []struct {
		name       string
		req        BrowseRepositoryRequest
		wantRef    string
		err        error
		want       *BrowseRepositoryResult
		wantKind   appusecase.ErrorKind
		wantCode   string
		wantDetail []appusecase.FieldError
	}{
		{
			name: "at main when no ref is given", req: BrowseRepositoryRequest{URI: "u"}, wantRef: "main",
			want: &BrowseRepositoryResult{Commit: "abc", Folder: []RepositoryFolder{
				{Path: "", NumberOfFeatures: 1},
				{Path: "features", NumberOfFeatures: 2, Index: true, Name: "F", Description: "d", Tags: []string{"smoke"}},
			}},
		},
		{
			name: "every problem of the request", req: BrowseRepositoryRequest{URI: "http://u:p@x/r.git", Ref: "-x"},
			wantKind: appusecase.ErrorKindInvalid, wantCode: appusecase.CodeInvalidRequest,
			wantDetail: []appusecase.FieldError{invalid("uri", "credentials go in git's credential helper, not in the URI"), invalid("ref", "must not start with -")},
		},
		{name: "git fails", req: BrowseRepositoryRequest{URI: "u", Ref: "v1"}, wantRef: "v1", err: errGitFailed, wantKind: appusecase.ErrorKindInvalid, wantCode: appusecase.CodeGitFailed},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Arrange
			projects := &servicemock.MockBasedProjectService{}
			if tt.wantRef != "" {
				projects.On("Browse", mock.Anything, tt.req.URI, tt.wantRef).Return(tree, tt.err)
			}
			uc := newBrowseRepositoryUseCase(projects, newTestMask())

			// Act
			got, err := uc.Execute(t.Context(), tt.req)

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
