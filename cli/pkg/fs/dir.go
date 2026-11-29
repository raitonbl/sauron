// Package fs holds file-system checks any layer may use.
package fs

import (
	"errors"
	"io/fs"
	"os"
)

var (
	ErrDirNotEmpty = errors.New("not empty")
	ErrNotDir      = errors.New("not a directory")
)

// CheckEmptyDir accepts a missing or empty directory; otherwise ErrDirNotEmpty, ErrNotDir or the read error.
func CheckEmptyDir(path string) error {
	entries, err := os.ReadDir(path)
	switch {
	case err == nil && len(entries) == 0, errors.Is(err, fs.ErrNotExist):
		return nil
	case err == nil:
		return ErrDirNotEmpty
	}
	if info, statErr := os.Stat(path); statErr == nil && !info.IsDir() {
		return ErrNotDir
	}
	return err //nolint:wrapcheck // the *fs.PathError names the path; callers wrap it
}
