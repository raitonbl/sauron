package usecase

import (
	"errors"
	"fmt"
	"io"
	"io/fs"
	"maps"
	"os"
	"path/filepath"
	"strings"
	"syscall"

	"github.com/raitonbl/sauron/cli/internal/app/config"
	appusecase "github.com/raitonbl/sauron/cli/internal/app/usecase"
)

const readFileRefused = "the file cannot be read"

const maxCollectionFileBytes = 1 << 20

// A collection holds at most one of them.
var parametersFileNames = []string{"parameters.yaml", "parameters.json"}

const (
	reasonCollectionNotAName    = "a collection's name, not a path"
	reasonCollectionNotFound    = "no such collection"
	reasonCollectionNotDir      = "not a directory"
	reasonCollectionUnreachable = "cannot be opened inside the work directory"
)

// The work directory's os.Root, which the caller closes, and the absolute path of the collection name inside it, or
// the field error that refuses it. Every read goes through the root, so a symlink that leads outside is refused.
func resolveCollection(workDirectory, name string) (*os.Root, string, *appusecase.FieldError) {
	refuse := func(code, reason string) (*os.Root, string, *appusecase.FieldError) {
		return nil, "", &appusecase.FieldError{Field: "project", Code: code, Reason: reason}
	}
	switch {
	case name == "":
		return refuse(appusecase.CodeInvalidRequest, "is required")
	case name == "." || name == ".." || strings.ContainsAny(name, `/\`):
		return refuse(appusecase.CodeInvalidRequest, reasonCollectionNotAName)
	}
	root, err := os.OpenRoot(workDirectory)
	if err != nil {
		return refuse(appusecase.CodePathNotFound, reasonCollectionUnreachable)
	}
	info, err := root.Stat(name)
	if err == nil && info.IsDir() {
		return root, filepath.Join(workDirectory, name), nil
	}
	_ = root.Close()
	switch {
	case errors.Is(err, fs.ErrNotExist):
		return refuse(appusecase.CodePathNotFound, reasonCollectionNotFound)
	case err != nil:
		return refuse(appusecase.CodePathNotFound, reasonCollectionUnreachable)
	}
	return refuse(appusecase.CodePathNotFound, reasonCollectionNotDir)
}

// As resolveCollection, for a route that names the collection in its path: any refusal is a 404.
func openCollection(workDirectory, name string) (*os.Root, string, error) {
	root, path, refusal := resolveCollection(workDirectory, name)
	if refusal != nil {
		return nil, "", appusecase.NotFound("collection", name)
	}
	return root, path, nil
}

// The collection's own root: the API names it inside root, the command line by its path.
func openCollectionDir(root *os.Root, collection, path string) (*os.Root, error) {
	var dir *os.Root
	var err error
	if root != nil {
		dir, err = root.OpenRoot(collection)
	} else {
		dir, err = os.OpenRoot(path)
	}
	if err != nil {
		return nil, fmt.Errorf("open collection: %w", err)
	}
	return dir, nil
}

// The parameters file of a collection: File is "" when it has none.
type collectionParameters struct {
	File   string
	ByName map[string]config.Parameter
}

// Reads the collection's parameters file through dir, the collection's own root. The error, a *config.SyntaxError,
// one error per problem, or a refused read, is the file's.
func readParameters(dir *os.Root, types map[string]config.Type) (collectionParameters, error) {
	var found []string
	for _, name := range parametersFileNames {
		if _, err := dir.Lstat(name); !errors.Is(err, fs.ErrNotExist) {
			found = append(found, name)
		}
	}
	switch len(found) {
	case 0:
		return collectionParameters{}, nil
	case 2:
		return collectionParameters{File: found[0]}, fmt.Errorf("%s and %s both exist: keep one", found[0], found[1])
	}
	out := collectionParameters{File: found[0]}
	data, err := readCollectionFile(dir, out.File)
	if e, ok := errors.AsType[*appusecase.Error](err); ok {
		reason := e.Reason
		switch {
		case e.Kind == appusecase.ErrorKindNotFound:
			reason = "not a regular file"
		case len(e.Detail) > 0:
			reason = e.Detail[0].Reason
		}
		return out, errors.New(reason)
	}
	if err != nil {
		return out, err
	}
	out.ByName, err = config.ReadParameters(out.File, data, types)
	return out, err
}

// Opened non-blocking, as a FIFO would wait for a writer, and through dir, so that no symlink leads out of it.
func readCollectionFile(dir *os.Root, name string) ([]byte, error) {
	f, err := dir.OpenFile(name, os.O_RDONLY|syscall.O_NONBLOCK, 0)
	switch {
	case errors.Is(err, fs.ErrNotExist):
		return nil, appusecase.NotFound("file", filepath.ToSlash(name))
	case err != nil:
		return nil, invalidRequest(readFileRefused, []appusecase.FieldError{{Field: "path", Code: appusecase.CodeInvalidRequest, Reason: "cannot be opened inside the collection"}}, nil)
	}
	defer func() { _ = f.Close() }()
	info, err := f.Stat()
	if err != nil {
		return nil, fmt.Errorf("read file: %w", err)
	}
	if !info.Mode().IsRegular() {
		return nil, appusecase.NotFound("file", filepath.ToSlash(name))
	}
	tooLarge := &appusecase.Error{Kind: appusecase.ErrorKindTooLarge, Code: appusecase.CodeFileTooLarge, Reason: "the file is larger than 1 MiB"}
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

// The configuration's parameters, and for each one not given, or given only whitespace, the default the parameters
// file of the collection at path declares. A feature file's run reads no parameters file; a file with problems
// declares nothing, as validation reports them.
func CollectionParameterDefaults(path string, cfg config.Configuration) map[string]string {
	out := maps.Clone(cfg.Parameters)
	if out == nil {
		out = map[string]string{}
	}
	// Stat, not open: opening a FIFO given as the feature file would consume the run's own read of it.
	if info, err := os.Stat(path); err != nil || !info.IsDir() {
		return out
	}
	dir, err := os.OpenRoot(path)
	if err != nil {
		return out
	}
	defer func() { _ = dir.Close() }()
	params, _ := readParameters(dir, cfg.Types)
	for name, p := range params.ByName {
		if p.Default != nil && strings.TrimSpace(out[name]) == "" {
			out[name] = config.ValueText(p.Default)
		}
	}
	return out
}
