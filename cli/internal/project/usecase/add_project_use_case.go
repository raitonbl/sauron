package usecase

import (
	"context"

	appusecase "github.com/raitonbl/sauron/cli/internal/app/usecase"
	"github.com/raitonbl/sauron/cli/internal/project/service"
)

type AddProjectRequest struct {
	URI, Ref, SubPath, Name, Description string
	Tags                                 []string
}

type AddProjectResult = Project

func newAddProjectUseCase(projects service.ProjectService) appusecase.UseCase[AddProjectRequest, *AddProjectResult] {
	return appusecase.NewUseCase(func(context.Context, AddProjectRequest) (*AddProjectResult, error) {
		return nil, errNotImplemented
	})
}
