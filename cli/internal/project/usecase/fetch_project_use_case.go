package usecase

import (
	"context"

	"github.com/raitonbl/sauron/cli/internal/app/config"
	appusecase "github.com/raitonbl/sauron/cli/internal/app/usecase"
	"github.com/raitonbl/sauron/cli/internal/project/service"
)

type FetchProjectRequest struct{ Name string }

type FetchProjectResult struct {
	Commit string `json:"commit,omitempty"`
}

func newFetchProjectUseCase(projects service.ProjectService, mask *config.SecretMask) appusecase.UseCase[FetchProjectRequest, *FetchProjectResult] {
	return appusecase.NewUseCase(func(ctx context.Context, req FetchProjectRequest) (*FetchProjectResult, error) {
		commit, err := projects.Fetch(ctx, req.Name)
		if err != nil {
			return nil, gitErrorOf(mask, projectErrorOf(req.Name, err))
		}
		return &FetchProjectResult{Commit: commit}, nil
	})
}
