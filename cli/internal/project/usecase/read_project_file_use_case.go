package usecase

import (
	"context"

	appusecase "github.com/raitonbl/sauron/cli/internal/app/usecase"
	"github.com/raitonbl/sauron/cli/internal/project/service"
)

type ReadProjectFileRequest struct{ Project, Commit, Path string }

// Masked.
type ReadProjectFileResult struct{ Text string }

func newReadProjectFileUseCase(projects service.ProjectService) appusecase.UseCase[ReadProjectFileRequest, *ReadProjectFileResult] {
	return appusecase.NewUseCase(func(context.Context, ReadProjectFileRequest) (*ReadProjectFileResult, error) {
		return nil, errNotImplemented
	})
}
