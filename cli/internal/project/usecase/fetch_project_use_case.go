package usecase

import (
	"context"
	"errors"

	appusecase "github.com/raitonbl/sauron/cli/internal/app/usecase"
	"github.com/raitonbl/sauron/cli/internal/project/service"
)

type FetchProjectRequest struct{ Name string }

type FetchProjectResult struct {
	Commit string `json:"commit,omitempty"`
}

func newFetchProjectUseCase(projects service.ProjectService) appusecase.UseCase[FetchProjectRequest, *FetchProjectResult] {
	return appusecase.NewUseCase(func(ctx context.Context, req FetchProjectRequest) (*FetchProjectResult, error) {
		commit, err := projects.Fetch(ctx, req.Name)
		switch {
		case errors.Is(err, service.ErrSubPathNotFound):
			return nil, appusecase.InvalidRequest("the project cannot be fetched", []appusecase.FieldError{appusecase.InvalidField("ref", "the project's sub-path is no longer a folder at its ref")})
		case err != nil:
			return nil, gitErrorOf(projectErrorOf(req.Name, err))
		}
		return &FetchProjectResult{Commit: commit}, nil
	})
}
