package usecase

import (
	"context"

	appusecase "github.com/raitonbl/sauron/cli/internal/app/usecase"
	"github.com/raitonbl/sauron/cli/internal/project/service"
)

type GetProjectRequest struct{ Name string }

type GetProjectResult = Project

func newGetProjectUseCase(projects service.ProjectService) appusecase.UseCase[GetProjectRequest, *GetProjectResult] {
	return appusecase.NewUseCase(func(ctx context.Context, req GetProjectRequest) (*GetProjectResult, error) {
		summary, err := projects.Get(ctx, req.Name)
		if err != nil {
			return nil, projectErrorOf(req.Name, err)
		}
		project := NewProject(summary)
		return &project, nil
	})
}
