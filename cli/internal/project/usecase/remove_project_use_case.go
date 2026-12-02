package usecase

import (
	"context"

	appusecase "github.com/raitonbl/sauron/cli/internal/app/usecase"
	"github.com/raitonbl/sauron/cli/internal/project/service"
)

type RemoveProjectRequest struct{ Name string }

type RemoveProjectResult struct{}

func newRemoveProjectUseCase(projects service.ProjectService) appusecase.UseCase[RemoveProjectRequest, *RemoveProjectResult] {
	return appusecase.NewUseCase(func(context.Context, RemoveProjectRequest) (*RemoveProjectResult, error) {
		return nil, errNotImplemented
	})
}
