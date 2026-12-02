package usecase

import (
	"context"

	appusecase "github.com/raitonbl/sauron/cli/internal/app/usecase"
	"github.com/raitonbl/sauron/cli/internal/project/service"
)

type BrowseRepositoryRequest struct{ URI, Ref string }

type BrowseRepositoryResult struct {
	Commit string             `json:"commit"`
	Folder []RepositoryFolder `json:"folder"`
}

type RepositoryFolder struct {
	Path             string   `json:"path"`
	NumberOfFeatures int      `json:"numberOfFeatures"`
	Index            bool     `json:"index"`
	Name             string   `json:"name,omitempty"`
	Description      string   `json:"description,omitempty"`
	Tags             []string `json:"tags,omitempty"`
}

func newBrowseRepositoryUseCase(projects service.ProjectService) appusecase.UseCase[BrowseRepositoryRequest, *BrowseRepositoryResult] {
	return appusecase.NewUseCase(func(context.Context, BrowseRepositoryRequest) (*BrowseRepositoryResult, error) {
		return nil, errNotImplemented
	})
}
