package usecase

import (
	"context"
	"errors"
	"strings"

	appusecase "github.com/raitonbl/sauron/cli/internal/app/usecase"
	"github.com/raitonbl/sauron/cli/internal/project/service"
)

const addRefused = "the project cannot be added"

type AddProjectRequest struct {
	URI, Ref, SubPath, Name, Description string
	Tags                                 []string
}

type AddProjectResult = Project

func newAddProjectUseCase(projects service.ProjectService) appusecase.UseCase[AddProjectRequest, *AddProjectResult] {
	return appusecase.NewUseCase(func(ctx context.Context, req AddProjectRequest) (*AddProjectResult, error) {
		add := service.AddRequest{
			URI: req.URI, Ref: req.Ref, SubPath: req.SubPath, Name: req.Name,
			Description: strings.TrimSpace(req.Description), Tags: appusecase.NormaliseTags(req.Tags),
		}
		if add.Ref == "" {
			add.Ref = service.DefaultRef
		}
		var details []appusecase.FieldError
		for _, problems := range [][]appusecase.FieldError{
			nameProblems(add.Name), uriProblems(add.URI), refProblems(add.Ref), subPathProblems(add.SubPath),
			appusecase.DescriptionProblems(add.Description), appusecase.TagProblems(add.Tags),
		} {
			details = append(details, problems...)
		}
		if len(details) > 0 {
			return nil, appusecase.InvalidRequest(addRefused, details)
		}
		summary, err := projects.Add(ctx, add)
		switch {
		case errors.Is(err, service.ErrNameTaken):
			return nil, appusecase.Conflict(appusecase.CodeProjectNameTaken, "a project of this name exists")
		case errors.Is(err, service.ErrSubPathNotFound):
			return nil, appusecase.InvalidRequest(addRefused, []appusecase.FieldError{appusecase.InvalidField("subPath", "not a folder at the ref")})
		case err != nil:
			return nil, gitErrorOf(err)
		}
		project := NewProject(summary)
		return &project, nil
	})
}
