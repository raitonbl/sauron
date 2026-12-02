package usecase

import (
	"context"

	appusecase "github.com/raitonbl/sauron/cli/internal/app/usecase"
	"github.com/raitonbl/sauron/cli/internal/project/service"
)

type FetchProjectRequest struct{ Name string }

type FetchProjectResult struct {
	Commit string `json:"commit,omitempty"`
}

func newFetchProjectUseCase(projects service.ProjectService) appusecase.UseCase[FetchProjectRequest, *FetchProjectResult] {
	return appusecase.NewUseCase(func(context.Context, FetchProjectRequest) (*FetchProjectResult, error) {
		return nil, errNotImplemented
	})
}
