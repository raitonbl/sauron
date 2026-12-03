package usecase

import (
	"context"
	"errors"

	appusecase "github.com/raitonbl/sauron/cli/internal/app/usecase"
	"github.com/raitonbl/sauron/cli/internal/project/service"
)

const updateRefused = "the project cannot be changed"

// Only ref is patchable: rest refuses any other member with ATTRIBUTE_NOT_PATCHABLE, and the use case refuses a
// local project's ref the same way.
type UpdateProjectRequest struct {
	Name string
	Ref  string
}

type UpdateProjectResult = Project

func newUpdateProjectUseCase(projects service.ProjectService) appusecase.UseCase[UpdateProjectRequest, *UpdateProjectResult] {
	return appusecase.NewUseCase(func(ctx context.Context, req UpdateProjectRequest) (*UpdateProjectResult, error) {
		if details := refProblems(req.Ref); len(details) > 0 {
			return nil, appusecase.InvalidRequest(updateRefused, details)
		}
		summary, err := projects.UpdateRef(ctx, req.Name, req.Ref)
		switch {
		case errors.Is(err, service.ErrNotGit):
			return nil, appusecase.InvalidRequest(updateRefused, []appusecase.FieldError{{Field: "ref", Code: appusecase.CodeAttributeNotPatchable, Reason: "a local project has no ref"}})
		case errors.Is(err, service.ErrSubPathNotFound):
			return nil, appusecase.InvalidRequest(updateRefused, []appusecase.FieldError{appusecase.InvalidField("ref", "the project's sub-path is not a folder at this ref")})
		case err != nil:
			return nil, gitErrorOf(projectErrorOf(req.Name, err))
		}
		project := NewProject(summary)
		return &project, nil
	})
}
