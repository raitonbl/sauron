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

// The absolute path of the collection name inside workDirectory, or the field error that refuses it.
// The name and its feature files are opened through an os.Root, so a symlink that leads outside the work
// directory is refused.
func resolveCollection(workDirectory, name string) (string, *FieldError) {
	refuse := func(code, reason string) (string, *FieldError) {
		return "", &FieldError{Field: "collection", Code: code, Reason: reason}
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
	defer func() { _ = root.Close() }()
	info, err := root.Stat(name)
	switch {
	case errors.Is(err, fs.ErrNotExist):
		return refuse(CodePathNotFound, reasonCollectionNotFound)
	case err != nil:
		return refuse(CodePathNotFound, reasonCollectionUnreachable)
	case !info.IsDir():
		return refuse(CodePathNotFound, reasonCollectionNotDir)
	}
	if !featuresStayInside(root, name) {
		return refuse(CodePathNotFound, reasonCollectionUnreachable)
	}
	return filepath.Join(workDirectory, name), nil
}

// Whether every feature file directly inside the collection, the files discovery reads, opens inside the root.
// shortcut: checked once before the run reads the files by path, so a symlink swapped in between is not
// caught; hand discovery an fs.FS of the root when that matters.
func featuresStayInside(root *os.Root, name string) bool {
	dir, err := root.Open(name)
	if err != nil {
		return false
	}
	defer func() { _ = dir.Close() }()
	entries, err := dir.ReadDir(-1)
	if err != nil {
		return false
	}
	for _, entry := range entries {
		if entry.Type()&fs.ModeSymlink == 0 || filepath.Ext(entry.Name()) != ".feature" {
			continue
		}
		if _, err := root.Stat(filepath.Join(name, entry.Name())); err != nil {
			return false
		}
	}
	return true
}
