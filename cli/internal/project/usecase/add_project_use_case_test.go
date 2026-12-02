package usecase

import (
	"errors"
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"

	"github.com/raitonbl/sauron/cli/internal/app/config"
	appusecase "github.com/raitonbl/sauron/cli/internal/app/usecase"
	execmodel "github.com/raitonbl/sauron/cli/internal/execution/model"
	"github.com/raitonbl/sauron/cli/internal/project/model"
	"github.com/raitonbl/sauron/cli/internal/project/service"
	"github.com/raitonbl/sauron/cli/internal/project/service/git"
	servicemock "github.com/raitonbl/sauron/cli/internal/project/service/mock"
)

var errGitFailed = fmt.Errorf("%w: fatal: could not read from https://git.example/s3cr3t", git.ErrGit)

func newTestMask() *config.SecretMask {
	mask := &config.SecretMask{}
	mask.Add("s3cr3t")
	return mask
}

func invalid(field, reason string) appusecase.FieldError {
	return appusecase.FieldError{Field: field, Code: appusecase.CodeInvalidRequest, Reason: reason}
}

func TestAddProjectUseCase(t *testing.T) {
	addedAt := time.Date(2026, 12, 2, 10, 0, 0, 0, time.UTC)
	summary := model.Summary{
		Project: execmodel.Project{Name: "ci", Kind: execmodel.ProjectKindGit, Path: "/home/projects/ci", URI: "https://git.example/ci.git", Ref: "main", Tags: []string{"smoke"}},
		AddedAt: addedAt,
	}
	tests := []struct {
		name       string
		req        AddProjectRequest
		wantAdd    *service.AddRequest
		addErr     error
		want       *AddProjectResult
		wantKind   appusecase.ErrorKind
		wantCode   string
		wantDetail []appusecase.FieldError
		wantMsg    string
	}{
		{
			name:    "added, normalised: ref main, description trimmed, tags trimmed and lowered",
			req:     AddProjectRequest{URI: "https://git.example/ci.git", Name: "ci", Description: "  CI  ", Tags: []string{" Smoke "}},
			wantAdd: &service.AddRequest{URI: "https://git.example/ci.git", Ref: "main", Name: "ci", Description: "CI", Tags: []string{"smoke"}},
			want:    &Project{Name: "ci", Kind: "git", Path: "/home/projects/ci", Tags: []string{"smoke"}, URI: "https://git.example/ci.git", Ref: "main", AddedAt: addedAt},
		},
		{
			name:    "an SSH URI, a sub-path and a ref",
			req:     AddProjectRequest{URI: "git@git.example:acme/ci.git", Ref: "v1.2", SubPath: "features/smoke", Name: "Ci.v1_x-2"},
			wantAdd: &service.AddRequest{URI: "git@git.example:acme/ci.git", Ref: "v1.2", SubPath: "features/smoke", Name: "Ci.v1_x-2", Tags: []string{}},
			want:    &Project{Name: "ci", Kind: "git", Path: "/home/projects/ci", Tags: []string{"smoke"}, URI: "https://git.example/ci.git", Ref: "main", AddedAt: addedAt},
		},
		{
			name:     "every problem of the request at once",
			req:      AddProjectRequest{URI: "-u https://x", Ref: "-r", SubPath: "../x", Name: ".hidden", Description: strings.Repeat("d", 281), Tags: []string{"a", "A", "no space", "b", "c", "d"}},
			wantKind: appusecase.ErrorKindInvalid, wantCode: appusecase.CodeInvalidRequest,
			wantDetail: []appusecase.FieldError{
				invalid("name", "1 to 64 letters, digits, dots, underscores and dashes, starting with a letter or a digit"),
				invalid("uri", "holds whitespace or a control character"),
				invalid("uri", "must not start with -"),
				invalid("ref", "must not start with -"),
				invalid("subPath", "a relative path inside the repository, / separated, with no . or .. segment"),
				invalid("description", "more than 280 characters"),
				invalid("tags", "more than 5 tags"),
				invalid("tags.1", "appears more than once"),
				invalid("tags.2", "1 to 32 lowercase letters, digits and dashes"),
			},
		},
		{
			name:     "required members",
			req:      AddProjectRequest{},
			wantKind: appusecase.ErrorKindInvalid, wantCode: appusecase.CodeInvalidRequest,
			wantDetail: []appusecase.FieldError{invalid("name", "is required"), invalid("uri", "is required")},
		},
		{
			name:     "credentials in an https URI",
			req:      AddProjectRequest{URI: "https://user:token@git.example/ci.git", Name: "ci"},
			wantKind: appusecase.ErrorKindInvalid, wantCode: appusecase.CodeInvalidRequest,
			wantDetail: []appusecase.FieldError{invalid("uri", "credentials go in git's credential helper, not in the URI")},
		},
		{
			name:     "credentials in an https URI that url.Parse rejects",
			req:      AddProjectRequest{URI: "HTTPS://user:ghp_TOKEN@github.com/o/r.git/%zz/..", Name: "ci"},
			wantKind: appusecase.ErrorKindInvalid, wantCode: appusecase.CodeInvalidRequest,
			wantDetail: []appusecase.FieldError{invalid("uri", "credentials go in git's credential helper, not in the URI")},
		},
		{
			name:     "lengths",
			req:      AddProjectRequest{URI: "https://x/" + strings.Repeat("u", 2039), Ref: strings.Repeat("r", 256), Name: strings.Repeat("n", 65)},
			wantKind: appusecase.ErrorKindInvalid, wantCode: appusecase.CodeInvalidRequest,
			wantDetail: []appusecase.FieldError{invalid("name", "1 to 64 letters, digits, dots, underscores and dashes, starting with a letter or a digit"), invalid("uri", "more than 2048 characters"), invalid("ref", "more than 255 characters")},
		},
		{
			name:     "sub-paths that leave the repository or name it oddly",
			req:      AddProjectRequest{URI: "u", Name: "ci", SubPath: "/abs"},
			wantKind: appusecase.ErrorKindInvalid, wantCode: appusecase.CodeInvalidRequest,
			wantDetail: []appusecase.FieldError{invalid("subPath", "a relative path inside the repository, / separated, with no . or .. segment")},
		},
		{
			name:     "a taken name",
			req:      AddProjectRequest{URI: "u", Name: "ci"},
			wantAdd:  &service.AddRequest{URI: "u", Ref: "main", Name: "ci", Tags: []string{}},
			addErr:   service.ErrNameTaken,
			wantKind: appusecase.ErrorKindConflict, wantCode: appusecase.CodeProjectNameTaken,
		},
		{
			name:     "a sub-path that is not a folder at the ref",
			req:      AddProjectRequest{URI: "u", Name: "ci", SubPath: "f"},
			wantAdd:  &service.AddRequest{URI: "u", Ref: "main", SubPath: "f", Name: "ci", Tags: []string{}},
			addErr:   fmt.Errorf("%w: f", service.ErrSubPathNotFound),
			wantKind: appusecase.ErrorKindInvalid, wantCode: appusecase.CodeInvalidRequest,
			wantDetail: []appusecase.FieldError{invalid("subPath", "not a folder at the ref")},
		},
		{
			name:     "git fails: its error, masked",
			req:      AddProjectRequest{URI: "u", Name: "ci"},
			wantAdd:  &service.AddRequest{URI: "u", Ref: "main", Name: "ci", Tags: []string{}},
			addErr:   errGitFailed,
			wantKind: appusecase.ErrorKindInvalid, wantCode: appusecase.CodeGitFailed,
			wantMsg: "git: fatal: could not read from https://git.example/***",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Arrange
			projects := &servicemock.MockBasedProjectService{}
			if tt.wantAdd != nil {
				projects.On("Add", mock.Anything, *tt.wantAdd).Return(summary, tt.addErr)
			}
			uc := newAddProjectUseCase(projects, newTestMask())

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
			if tt.wantMsg != "" {
				assert.Equal(t, tt.wantMsg, refused.Message)
			}
		})
	}
}

func TestAddProjectUseCaseReturnsAnyOtherFailure(t *testing.T) {
	// Arrange
	boom := errors.New("boom")
	projects := &servicemock.MockBasedProjectService{}
	projects.On("Add", mock.Anything, mock.Anything).Return(model.Summary{}, boom)
	uc := newAddProjectUseCase(projects, newTestMask())

	// Act
	_, err := uc.Execute(t.Context(), AddProjectRequest{URI: "u", Name: "ci"})

	// Assert
	assert.ErrorIs(t, err, boom)
}
