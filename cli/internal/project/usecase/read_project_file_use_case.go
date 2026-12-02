package usecase

import (
	"context"
	"errors"
	"io/fs"
	"path/filepath"
	"slices"

	"github.com/raitonbl/sauron/cli/internal/app/config"
	appusecase "github.com/raitonbl/sauron/cli/internal/app/usecase"
	"github.com/raitonbl/sauron/cli/internal/project/service"
)

const readFileRefused = "the file cannot be read"

// What a project's files are named: a run reads a .feature file, the index and the values file, directly in the folder.
var readableFiles = []string{"index.yaml", "index.json", "values.yaml", "values.json"}

type ReadProjectFileRequest struct{ Project, Commit, Path string }

// Masked.
type ReadProjectFileResult struct{ Text string }

func newReadProjectFileUseCase(projects service.ProjectService, mask *config.SecretMask) appusecase.UseCase[ReadProjectFileRequest, *ReadProjectFileResult] {
	return appusecase.NewUseCase(func(ctx context.Context, req ReadProjectFileRequest) (*ReadProjectFileResult, error) {
		if !isReadable(req.Path) {
			return nil, appusecase.InvalidRequest(readFileRefused, []appusecase.FieldError{{Field: "path", Code: appusecase.CodeInvalidRequest, Reason: "not the path of a .feature file, the index or the values file directly inside the project"}})
		}
		data, err := projects.ReadFile(ctx, req.Project, req.Commit, req.Path)
		if err != nil {
			return nil, readFileErrorOf(req, err)
		}
		return &ReadProjectFileResult{Text: mask.Mask(string(data))}, nil
	})
}

func isReadable(path string) bool {
	if path == "" || filepath.Base(path) != path || !filepath.IsLocal(path) {
		return false
	}
	return filepath.Ext(path) == ".feature" || slices.Contains(readableFiles, path)
}

func readFileErrorOf(req ReadProjectFileRequest, err error) error {
	switch {
	case errors.Is(err, fs.ErrNotExist):
		return appusecase.NotFound("file", req.Path)
	case errors.Is(err, service.ErrFileTooLarge):
		return &appusecase.Error{Kind: appusecase.ErrorKindTooLarge, Code: appusecase.CodeFileTooLarge, Reason: "the file is larger than 1 MiB"}
	case errors.Is(err, service.ErrFileUnreadable):
		return appusecase.InvalidRequest(readFileRefused, []appusecase.FieldError{{Field: "path", Code: appusecase.CodeInvalidRequest, Reason: "cannot be opened inside the project"}})
	}
	return projectErrorOf(req.Project, err)
}
