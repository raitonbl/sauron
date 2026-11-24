package service

import (
	"errors"
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/require"
	"go.opentelemetry.io/otel/trace/noop"
)

var (
	errBoom  = errors.New("boom")
	errHook  = errors.New("hook failed")
	errOpen  = errors.New("permission denied")
	errWrite = errors.New("disk full")
	errClose = errors.New("cannot close")
)

// writeFiles writes files, by slash-separated path, under a new temporary directory and
// returns it.
func writeFiles(t *testing.T, files map[string]string) string {
	t.Helper()
	dir := t.TempDir()
	for name, content := range files {
		path := filepath.Join(dir, filepath.FromSlash(name))
		require.NoError(t, os.MkdirAll(filepath.Dir(path), 0o755))
		require.NoError(t, os.WriteFile(path, []byte(content), 0o600))
	}
	return dir
}

// newFeature parses content as the feature file at path.
func newFeature(t *testing.T, path, content string) Feature {
	t.Helper()
	dir := writeFiles(t, map[string]string{path: content})
	feature, err := NewParser(noop.NewTracerProvider().Tracer("")).Parse(t.Context(), Source{Path: filepath.Join(dir, path)})
	require.NoError(t, err)
	return feature
}

// unreadable takes every permission from path until the test ends, and skips the test
// where that does not make path unreadable (as root, or on a filesystem that ignores modes).
func unreadable(t *testing.T, path string) {
	t.Helper()
	info, err := os.Stat(path)
	require.NoError(t, err)
	require.NoError(t, os.Chmod(path, 0o000))
	t.Cleanup(func() { _ = os.Chmod(path, info.Mode().Perm()) })
	if f, err := os.Open(path); err == nil {
		_ = f.Close()
		t.Skip("the mode does not make the file unreadable here")
	}
}

// lock leaves dir/locked holding a file it cannot lose, so removing dir fails, and returns
// the folder to unlock.
func lock(dir string) (string, error) {
	locked := filepath.Join(dir, "locked")
	if err := os.Mkdir(locked, 0o700); err != nil {
		return "", err
	}
	if err := os.WriteFile(filepath.Join(locked, "f"), nil, 0o600); err != nil {
		return "", err
	}
	return locked, os.Chmod(locked, 0o500)
}

// requireLockable skips the test where lock does not stop a removal (as root, or on a
// filesystem that ignores modes).
func requireLockable(t *testing.T) {
	t.Helper()
	dir := t.TempDir()
	locked, err := lock(dir)
	require.NoError(t, err)
	if os.RemoveAll(dir) == nil {
		t.Skip("a folder's mode does not stop a removal here")
	}
	require.NoError(t, os.Chmod(locked, 0o700))
}
