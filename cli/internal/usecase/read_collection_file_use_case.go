package usecase

import (
	"context"
	"path/filepath"
	"slices"

	"github.com/raitonbl/sauron/cli/internal/app/config"
)

// Path is a file name directly inside the collection: a run reads no subfolder.
type ReadCollectionFileRequest struct {
	Collection string
	Path       string
}

type ReadCollectionFileResult struct {
	Text string
}

const readFileRefused = "the file cannot be read"

type readCollectionFileUseCase struct {
	mask *config.SecretMask
	cfg  config.Configuration
}

func newReadCollectionFileUseCase(mask *config.SecretMask, cfg config.Configuration) UseCase[ReadCollectionFileRequest, *ReadCollectionFileResult] {
	return &readCollectionFileUseCase{mask: mask, cfg: cfg}
}

// The text is masked: it is sent in a response.
func (u *readCollectionFileUseCase) Execute(_ context.Context, req ReadCollectionFileRequest) (*ReadCollectionFileResult, error) {
	root, _, err := openCollection(u.cfg.Web.WorkDirectory, req.Collection)
	if err != nil {
		return nil, err
	}
	defer func() { _ = root.Close() }()
	name := filepath.FromSlash(req.Path)
	readable := filepath.Ext(name) == ".feature" || slices.Contains(parametersFileNames, name)
	if !readable || filepath.Base(name) != name || !filepath.IsLocal(name) {
		return nil, invalidRequest(readFileRefused, []FieldError{{Field: "path", Code: CodeInvalidRequest, Reason: "not the path of a .feature file or of the parameters file inside the collection"}}, nil)
	}
	dir, err := openCollectionDir(root, req.Collection, "")
	if err != nil {
		return nil, err
	}
	defer func() { _ = dir.Close() }()
	data, err := readCollectionFile(dir, name)
	if err != nil {
		return nil, err
	}
	return &ReadCollectionFileResult{Text: u.mask.Mask(string(data))}, nil
}
