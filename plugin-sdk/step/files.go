package step

import (
	"errors"
	"fmt"
	"path/filepath"
	"strings"
)

var (
	// ErrNoFile is returned by Files.GetFile for a name no step has set.
	ErrNoFile = errors.New("step: no file")
	// ErrOutsideDir is returned for a file that is not inside the scenario's folder.
	ErrOutsideDir = errors.New("step: file outside the scenario's folder")
)

// Files are the files the steps and plugins of a scenario share, by name. A file is on
// disk, inside the scenario's folder, which Sauron removes once the scenario ends; what
// is shared is its path, never its content. Names follow the rule of the values' keys,
// so a file reads as {{ .Files.name }}, and the last file set under a name wins.
type Files interface {
	// GetFile returns the absolute path of the file set under name, or ErrNoFile.
	GetFile(name string) (string, error)
	// SetFile sets the file at path, absolute or relative to Dir and inside it, under
	// name. The file is written first; SetFile only names it.
	SetFile(name, path string) error
	// UnsetFile removes name; the file stays on disk until the scenario ends.
	UnsetFile(name string) error
	// Dir is the scenario's folder, where the files are written.
	Dir() string
	// Files returns a copy of every name and its file's absolute path.
	Files() map[string]string
}

// ResolveFile checks name and returns the clean absolute path of path, relative to dir
// unless absolute. It returns ErrOutsideDir unless the path is inside dir. The check is
// lexical: symbolic links are not followed.
func ResolveFile(dir, name, path string) (string, error) {
	if err := CheckKey(name); err != nil {
		return "", err
	}
	if !filepath.IsAbs(path) {
		path = filepath.Join(dir, path)
	}
	path = filepath.Clean(path)
	rel, err := filepath.Rel(filepath.Clean(dir), path)
	if dir == "" || err != nil || rel == "." || rel == ".." || strings.HasPrefix(rel, ".."+string(filepath.Separator)) {
		return "", fmt.Errorf("%w: %q: %q", ErrOutsideDir, name, path)
	}
	return path, nil
}
