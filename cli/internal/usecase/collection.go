package usecase

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
)

const (
	reasonCollectionNotAName    = "a collection's name, not a path"
	reasonCollectionNotFound    = "no such collection"
	reasonCollectionNotDir      = "not a directory"
	reasonCollectionUnreachable = "cannot be opened inside the work directory"
)

// The work directory's os.Root, which the caller closes, and the absolute path of the collection name inside it, or
// the field error that refuses it. Every read goes through the root, so a symlink that leads outside is refused.
func resolveCollection(workDirectory, name string) (*os.Root, string, *FieldError) {
	refuse := func(code, reason string) (*os.Root, string, *FieldError) {
		return nil, "", &FieldError{Field: "collection", Code: code, Reason: reason}
	}
	switch {
	case name == "":
		return refuse(CodeInvalidRequest, "is required")
	case name == "." || name == ".." || strings.ContainsAny(name, `/\`):
		return refuse(CodeInvalidRequest, reasonCollectionNotAName)
	}
	root, err := os.OpenRoot(workDirectory)
	if err != nil {
		return refuse(CodePathNotFound, reasonCollectionUnreachable)
	}
	info, err := root.Stat(name)
	if err == nil && info.IsDir() {
		return root, filepath.Join(workDirectory, name), nil
	}
	_ = root.Close()
	switch {
	case errors.Is(err, fs.ErrNotExist):
		return refuse(CodePathNotFound, reasonCollectionNotFound)
	case err != nil:
		return refuse(CodePathNotFound, reasonCollectionUnreachable)
	}
	return refuse(CodePathNotFound, reasonCollectionNotDir)
}

// As resolveCollection, for a route that names the collection in its path: any refusal is a 404.
func openCollection(workDirectory, name string) (*os.Root, string, error) {
	root, path, refusal := resolveCollection(workDirectory, name)
	if refusal != nil {
		return nil, "", notFound("collection", name)
	}
	return root, path, nil
}
