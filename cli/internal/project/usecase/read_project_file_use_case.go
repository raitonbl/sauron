package usecase

import (
	"context"
	"errors"
	"io/fs"

	"github.com/raitonbl/sauron/cli/internal/app/config"
	appusecase "github.com/raitonbl/sauron/cli/internal/app/usecase"
	"github.com/raitonbl/sauron/cli/internal/project/service"
)

const readFileRefused = "the file cannot be read"

type ReadProjectFileRequest struct{ Project, Commit, Path string }

type ReadProjectFileResult struct{ MaskedText string }

func newReadProjectFileUseCase(projects service.ProjectService, mask *config.SecretMask) appusecase.UseCase[ReadProjectFileRequest, *ReadProjectFileResult] {
	return appusecase.NewUseCase(func(ctx context.Context, req ReadProjectFileRequest) (*ReadProjectFileResult, error) {
		if !service.IsProjectFile(req.Path) {
			return nil, appusecase.InvalidRequest(readFileRefused, []appusecase.FieldError{appusecase.InvalidField("path", "not the path of a .feature file directly inside the project or one folder down, nor of the index, the values file or a preset file directly inside it")})
		}
		data, err := projects.ReadFile(ctx, req.Project, req.Commit, req.Path)
		if err != nil {
			return nil, readFileErrorOf(req, err)
		}
		return &ReadProjectFileResult{MaskedText: mask.Mask(string(data))}, nil
	})
}

func readFileErrorOf(req ReadProjectFileRequest, err error) error {
	switch {
	case errors.Is(err, fs.ErrNotExist):
		return appusecase.NotFound("file", req.Path)
	case errors.Is(err, service.ErrFileTooLarge):
		return appusecase.TooLarge(appusecase.CodeFileTooLarge, "the file is larger than 1 MiB")
	case errors.Is(err, service.ErrFileUnreadable):
		return appusecase.InvalidRequest(readFileRefused, []appusecase.FieldError{appusecase.InvalidField("path", "cannot be opened inside the project")})
	}
	return projectErrorOf(req.Project, err)
}
