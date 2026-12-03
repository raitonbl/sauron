package usecase

import (
	"context"

	appusecase "github.com/raitonbl/sauron/cli/internal/app/usecase"
	"github.com/raitonbl/sauron/cli/internal/project/service"
)

type RemoveProjectRequest struct{ Name string }

type RemoveProjectResult struct{}

func newRemoveProjectUseCase(projects service.ProjectService) appusecase.UseCase[RemoveProjectRequest, *RemoveProjectResult] {
	return appusecase.NewUseCase(func(ctx context.Context, req RemoveProjectRequest) (*RemoveProjectResult, error) {
		if err := projects.Remove(ctx, req.Name); err != nil {
			return nil, projectErrorOf(req.Name, err)
		}
		return &RemoveProjectResult{}, nil
	})
}
