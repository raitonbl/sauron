package fs

import (
	"io/fs"
	"os"
	"path/filepath"
)

// Writes a temporary file beside path and renames it over path, so a reader sees the old content or the new, never
// part of one. The folder must exist; the temporary file is removed on failure.
func WriteFileAtomic(path string, content []byte, perm fs.FileMode) error {
	f, err := os.CreateTemp(filepath.Dir(path), "."+filepath.Base(path)+".tmp-*")
	if err != nil {
		return err //nolint:wrapcheck // the *fs.PathError names the path; callers wrap it
	}
	_, err = f.Write(content)
	if closeErr := f.Close(); err == nil {
		err = closeErr
	}
	if err == nil {
		err = os.Chmod(f.Name(), perm)
	}
	if err == nil {
		err = os.Rename(f.Name(), path)
	}
	if err != nil {
		_ = os.Remove(f.Name())
	}
	return err //nolint:wrapcheck // the *fs.PathError names the path; callers wrap it
}
