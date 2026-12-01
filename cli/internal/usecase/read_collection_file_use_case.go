package usecase

import (
	"context"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"syscall"

	"github.com/raitonbl/sauron/cli/internal/app/config"
)

const maxCollectionFileBytes = 1 << 20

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
	if filepath.Ext(name) != ".feature" || filepath.Base(name) != name || !filepath.IsLocal(name) {
		return nil, invalidRequest(readFileRefused, []FieldError{{Field: "path", Code: CodeInvalidRequest, Reason: "not a .feature file's path inside the collection"}}, nil)
	}
	data, err := u.read(root, req.Collection, name)
	if err != nil {
		return nil, err
	}
	return &ReadCollectionFileResult{Text: u.mask.Mask(string(data))}, nil
}

// Reads through a root opened on the collection itself, so that no symlink leads out of it.
func (u *readCollectionFileUseCase) read(root *os.Root, collection, name string) ([]byte, error) {
	dir, err := root.OpenRoot(collection)
	if err != nil {
		return nil, fmt.Errorf("read file: %w", err)
	}
	defer func() { _ = dir.Close() }()
	// Non-blocking, or opening a FIFO would wait for a writer.
	f, err := dir.OpenFile(name, os.O_RDONLY|syscall.O_NONBLOCK, 0)
	switch {
	case errors.Is(err, fs.ErrNotExist):
		return nil, notFound("file", filepath.ToSlash(name))
	case err != nil:
		return nil, invalidRequest(readFileRefused, []FieldError{{Field: "path", Code: CodeInvalidRequest, Reason: "cannot be opened inside the collection"}}, nil)
	}
	defer func() { _ = f.Close() }()
	info, err := f.Stat()
	if err != nil {
		return nil, fmt.Errorf("read file: %w", err)
	}
	if !info.Mode().IsRegular() {
		return nil, notFound("file", filepath.ToSlash(name))
	}
	tooLarge := &Error{Kind: ErrorKindTooLarge, Code: CodeFileTooLarge, Reason: "the file is larger than 1 MiB"}
	if info.Size() > maxCollectionFileBytes {
		return nil, tooLarge
	}
	// Measured again as read: the file may grow after Stat.
	data, err := io.ReadAll(io.LimitReader(f, maxCollectionFileBytes+1))
	if err != nil {
		return nil, fmt.Errorf("read file: %w", err)
	}
	if len(data) > maxCollectionFileBytes {
		return nil, tooLarge
	}
	return data, nil
}
