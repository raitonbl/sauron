package usecase

import (
	"context"

	appusecase "github.com/raitonbl/sauron/cli/internal/app/usecase"
	"github.com/raitonbl/sauron/cli/internal/project/service"
)

// Only ref is patchable: rest refuses any other member with ATTRIBUTE_NOT_PATCHABLE, and the use case refuses a
// local project's ref the same way.
type UpdateProjectRequest struct {
	Name string
	Ref  string
}

type UpdateProjectResult = Project

func newUpdateProjectUseCase(projects service.ProjectService) appusecase.UseCase[UpdateProjectRequest, *UpdateProjectResult] {
	return appusecase.NewUseCase(func(context.Context, UpdateProjectRequest) (*UpdateProjectResult, error) {
		return nil, errNotImplemented
	})
}
