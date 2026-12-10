package usecase

import (
	"context"

	appusecase "github.com/raitonbl/sauron/cli/internal/app/usecase"
	"github.com/raitonbl/sauron/cli/internal/project/model"
	"github.com/raitonbl/sauron/cli/internal/project/service"
)

type BrowseRepositoryRequest struct{ URI, Ref string }

type BrowseRepositoryResult struct {
	Commit string             `json:"commit"`
	Folder []RepositoryFolder `json:"folder"`
}

type RepositoryFolder struct {
	Path             string `json:"path"`
	NumberOfFeatures int    `json:"numberOfFeatures"`
	Index            bool   `json:"index"`
	IndexFile        string `json:"indexFile,omitempty"`
	ValuesFile       string `json:"valuesFile,omitempty"`
	// Nil for a folder with no index.
	NumberOfScenarios  *int     `json:"numberOfScenarios,omitempty"`
	NumberOfParameters *int     `json:"numberOfParameters,omitempty"`
	NumberOfTypes      *int     `json:"numberOfTypes,omitempty"`
	Name               string   `json:"name,omitempty"`
	Description        string   `json:"description,omitempty"`
	Tags               []string `json:"tags,omitempty"`
}

func newBrowseRepositoryUseCase(projects service.ProjectService) appusecase.UseCase[BrowseRepositoryRequest, *BrowseRepositoryResult] {
	return appusecase.NewUseCase(func(ctx context.Context, req BrowseRepositoryRequest) (*BrowseRepositoryResult, error) {
		if req.Ref == "" {
			req.Ref = service.DefaultRef
		}
		if details := append(uriProblems(req.URI), refProblems(req.Ref)...); len(details) > 0 {
			return nil, appusecase.InvalidRequest("the repository cannot be browsed", details)
		}
		tree, err := projects.Browse(ctx, req.URI, req.Ref)
		if err != nil {
			return nil, gitErrorOf(err)
		}
		folders := make([]RepositoryFolder, 0, len(tree.Folders))
		for _, f := range tree.Folders {
			folders = append(folders, newRepositoryFolder(f))
		}
		return &BrowseRepositoryResult{Commit: tree.Commit, Folder: folders}, nil
	})
}

func newRepositoryFolder(f model.Folder) RepositoryFolder {
	folder := RepositoryFolder{
		Path: f.Path, NumberOfFeatures: f.NumberOfFeatures, Index: f.Index, IndexFile: f.IndexFile, ValuesFile: f.ValuesFile,
		Name: f.Name, Description: f.Description, Tags: f.Tags,
	}
	if f.Index {
		folder.NumberOfScenarios, folder.NumberOfParameters, folder.NumberOfTypes = &f.NumberOfScenarios, &f.NumberOfParameters, &f.NumberOfTypes
	}
	return folder
}
