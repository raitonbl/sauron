package usecase

import (
	"context"

	appusecase "github.com/raitonbl/sauron/cli/internal/app/usecase"
	"github.com/raitonbl/sauron/cli/internal/project/service"
)

type GetProjectRequest struct{ Name string }

type GetProjectResult = Project

func newGetProjectUseCase(projects service.ProjectService) appusecase.UseCase[GetProjectRequest, *GetProjectResult] {
	return appusecase.NewUseCase(func(context.Context, GetProjectRequest) (*GetProjectResult, error) {
		return nil, errNotImplemented
	})
}
