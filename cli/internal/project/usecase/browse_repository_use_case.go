package usecase

import (
	"context"

	"github.com/raitonbl/sauron/cli/internal/app/config"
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

func newBrowseRepositoryUseCase(projects service.ProjectService, mask *config.SecretMask) appusecase.UseCase[BrowseRepositoryRequest, *BrowseRepositoryResult] {
	return appusecase.NewUseCase(func(ctx context.Context, req BrowseRepositoryRequest) (*BrowseRepositoryResult, error) {
		if req.Ref == "" {
			req.Ref = defaultRef
		}
		if details := append(uriProblems(req.URI), refProblems(req.Ref)...); len(details) > 0 {
			return nil, appusecase.InvalidRequest("the repository cannot be browsed", details)
		}
		tree, err := projects.Browse(ctx, req.URI, req.Ref)
		if err != nil {
			return nil, gitErrorOf(mask, err)
		}
		folders := make([]RepositoryFolder, 0, len(tree.Folders))
		for _, f := range tree.Folders {
			folders = append(folders, RepositoryFolder(f))
		}
		return &BrowseRepositoryResult{Commit: tree.Commit, Folder: folders}, nil
	})
}
