package usecase

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"

	"github.com/raitonbl/sauron/cli/internal/app/config"
	appusecase "github.com/raitonbl/sauron/cli/internal/app/usecase"
	"github.com/raitonbl/sauron/cli/internal/execution/model"
	"github.com/raitonbl/sauron/cli/internal/execution/service"
	servicemock "github.com/raitonbl/sauron/cli/internal/execution/service/mock"
)

func TestListProjectTypesUseCase(t *testing.T) {
	stage := ProjectType{Name: "stage", Schema: ParameterSchema{Type: config.TypeString, Enum: []any{"dev", "prod"}}, Description: "A stage.", Examples: []string{"dev"}}
	version := ProjectType{Name: "version", Schema: ParameterSchema{Type: config.TypeString, Pattern: "^[0-9.]+$"}}
	types := map[string]config.Type{
		"version": {Type: config.TypeString, Pattern: "^[0-9.]+$"},
		"stage":   {Type: config.TypeString, Enum: []any{"dev", "prod"}, Description: "A stage.", Examples: []any{"dev"}},
	}
	tests := []struct {
		name  string
		types map[string]config.Type
		page  appusecase.PageRequest
		want  *ListProjectTypesResult
	}{
		{name: "the index's custom types, sorted by name", types: types, want: &appusecase.Page[ProjectType]{Items: []ProjectType{stage, version}, Total: 2}},
		{name: "a page", types: types, page: appusecase.PageRequest{Offset: 1, Limit: 1}, want: &appusecase.Page[ProjectType]{Items: []ProjectType{version}, Total: 2}},
		{name: "an index that defines none", want: &appusecase.Page[ProjectType]{Items: []ProjectType{}, Total: 0}},
		{
			name:  "the texts masked",
			types: map[string]config.Type{"env": {Type: config.TypeString, Enum: []any{"dev", "s3cret"}, Pattern: "^(dev|s3cret)$", Description: "Not s3cret.", Examples: []any{"s3cret"}}},
			want: &appusecase.Page[ProjectType]{Items: []ProjectType{
				{Name: "env", Schema: ParameterSchema{Type: config.TypeString, Enum: []any{"dev", "***"}, Pattern: "^(dev|***)$"}, Description: "Not ***.", Examples: []string{"***"}},
			}, Total: 1},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Arrange
			dir := t.TempDir()
			writeFiles(t, dir, map[string]string{"features/a.feature": "Feature: A\n"})
			src := featuresSource(t, dir, model.Project{Name: "features", Types: tt.types})
			resolver := &servicemock.MockBasedProjectResolver{}
			resolver.On("Open", mock.Anything, "features", testCommit).Return(src, nil).Once()
			mask := config.NewSecretMask(config.Configuration{Repository: config.Repository{Token: "s3cret"}})
			uc := newListProjectTypesUseCase(listProjectTypesUseCaseParams{Mask: mask, Resolver: resolver})

			// Act
			got, err := uc.Execute(t.Context(), ListProjectTypesRequest{Project: "features", Commit: testCommit, PageRequest: tt.page})

			// Assert
			require.NoError(t, err)
			assert.Equal(t, tt.want, got)
			resolver.AssertExpectations(t)
			assert.True(t, closedSource(src))
		})
	}
}

func TestListProjectTypesUseCaseRefusesTheAPIsProject(t *testing.T) {
	tests := []struct {
		name     string
		open     error
		wantKind appusecase.ErrorKind
		wantCode string
	}{
		{name: "a project home does not hold", open: service.ErrProjectNotFound, wantKind: appusecase.ErrorKindNotFound, wantCode: appusecase.CodeNotFound},
		{name: "a moved clone", open: service.ErrCommitChanged, wantKind: appusecase.ErrorKindConflict, wantCode: appusecase.CodeCommitChanged},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Arrange
			resolver := &servicemock.MockBasedProjectResolver{}
			resolver.On("Open", mock.Anything, "features", testCommit).Return(nil, tt.open).Once()
			uc := newListProjectTypesUseCase(listProjectTypesUseCaseParams{Mask: &config.SecretMask{}, Resolver: resolver})

			// Act
			got, err := uc.Execute(t.Context(), ListProjectTypesRequest{Project: "features", Commit: testCommit})

			// Assert
			assert.Nil(t, got)
			assert.Equal(t, tt.wantCode, requireRefusal(t, err, tt.wantKind).Code)
		})
	}
}
