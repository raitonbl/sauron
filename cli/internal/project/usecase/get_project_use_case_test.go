package usecase

import (
	"errors"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	appusecase "github.com/raitonbl/sauron/cli/internal/app/usecase"
	execmodel "github.com/raitonbl/sauron/cli/internal/execution/model"
	execservice "github.com/raitonbl/sauron/cli/internal/execution/service"
	"github.com/raitonbl/sauron/cli/internal/project/model"
	servicemock "github.com/raitonbl/sauron/cli/internal/project/service/mock"
)

func TestGetProjectUseCase(t *testing.T) {
	boom := errors.New("boom")
	summary := model.Summary{
		Project:          execmodel.Project{Name: "alpha", Kind: execmodel.ProjectKindGit, Path: "/home/projects/alpha", URI: "u", Ref: "main", SubPath: "f", Description: "d", Tags: []string{"t"}},
		NumberOfFeatures: 3,
		AddedAt:          time.Date(2026, 12, 2, 10, 0, 0, 0, time.UTC),
	}
	tests := []struct {
		name     string
		summary  model.Summary
		err      error
		want     *Project
		wantKind appusecase.ErrorKind
		wantErr  error
	}{
		{name: "found", summary: summary, want: &Project{Name: "alpha", Kind: "git", Path: "/home/projects/alpha", Description: "d", Tags: []string{"t"}, NumberOfFeatures: 3, URI: "u", Ref: "main", SubPath: "f", AddedAt: summary.AddedAt}},
		{name: "no tags is an empty list", summary: model.Summary{Project: execmodel.Project{Name: "alpha"}}, want: &Project{Name: "alpha", Tags: []string{}}},
		{name: "unknown", err: execservice.ErrProjectNotFound, wantKind: appusecase.ErrorKindNotFound},
		{name: "any other failure", err: boom, wantErr: boom},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Arrange
			projects := &servicemock.MockBasedProjectService{}
			projects.On("Get", t.Context(), "alpha").Return(tt.summary, tt.err)
			uc := newGetProjectUseCase(projects)

			// Act
			got, err := uc.Execute(t.Context(), GetProjectRequest{Name: "alpha"})

			// Assert
			assert.Equal(t, tt.want, got)
			switch {
			case tt.wantKind != 0:
				refused := requireRefusal(t, err, tt.wantKind)
				assert.Equal(t, appusecase.CodeNotFound, refused.Code)
			case tt.wantErr != nil:
				assert.ErrorIs(t, err, tt.wantErr)
			default:
				require.NoError(t, err)
			}
		})
	}
}
