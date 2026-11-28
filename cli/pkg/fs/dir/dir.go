// Package dir holds checks on a directory any layer may use.
package dir

import (
	"errors"
	"io/fs"
	"os"
)

var (
	ErrNotEmpty     = errors.New("not empty")
	ErrNotDirectory = errors.New("not a directory")
)

// CheckEmpty accepts a missing or empty directory; otherwise ErrNotEmpty, ErrNotDirectory or the read error.
func CheckEmpty(path string) error {
	entries, err := os.ReadDir(path)
	switch {
	case err == nil && len(entries) == 0, errors.Is(err, fs.ErrNotExist):
		return nil
	case err == nil:
		return ErrNotEmpty
	}
	if info, statErr := os.Stat(path); statErr == nil && !info.IsDir() {
		return ErrNotDirectory
	}
	return err //nolint:wrapcheck // the *fs.PathError names the path; callers wrap it
}
