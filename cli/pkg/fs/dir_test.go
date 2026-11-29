package fs

import (
	"io/fs"
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestCheckEmptyDir(t *testing.T) {
	tests := []struct {
		name    string
		path    func(t *testing.T) string
		wantErr error
	}{
		{name: "missing", path: func(t *testing.T) string { return filepath.Join(t.TempDir(), "absent") }},
		{name: "empty", path: func(t *testing.T) string { return t.TempDir() }},
		{name: "holding a file", path: holdingAFile, wantErr: ErrDirNotEmpty},
		{name: "a file", path: aFile, wantErr: ErrNotDir},
		{name: "unreadable", path: unreadable, wantErr: fs.ErrPermission},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Arrange
			path := tt.path(t)

			// Act
			err := CheckEmptyDir(path)

			// Assert
			if tt.wantErr != nil {
				require.ErrorIs(t, err, tt.wantErr)
				return
			}
			require.NoError(t, err)
		})
	}
}

func TestCheckEmptyDirReturnsTheSentinelsBare(t *testing.T) {
	tests := []struct {
		name    string
		path    func(t *testing.T) string
		want    error
		wantMsg string
	}{
		{name: "holding a file", path: holdingAFile, want: ErrDirNotEmpty, wantMsg: "not empty"},
		{name: "a file", path: aFile, want: ErrNotDir, wantMsg: "not a directory"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Arrange
			path := tt.path(t)

			// Act
			err := CheckEmptyDir(path)

			// Assert
			assert.Same(t, tt.want, err)
			assert.EqualError(t, err, tt.wantMsg)
		})
	}
}

func holdingAFile(t *testing.T) string {
	t.Helper()
	path := t.TempDir()
	require.NoError(t, os.WriteFile(filepath.Join(path, "a.txt"), nil, 0o600))
	return path
}

func aFile(t *testing.T) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "a.txt")
	require.NoError(t, os.WriteFile(path, nil, 0o600))
	return path
}

// unreadable skips when the process may read a mode 0 directory anyway (root, or a filesystem without modes).
func unreadable(t *testing.T) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "locked")
	require.NoError(t, os.Mkdir(path, 0o700))
	require.NoError(t, os.Chmod(path, 0o000))
	t.Cleanup(func() { _ = os.Chmod(path, 0o700) })
	if _, err := os.ReadDir(path); err == nil {
		t.Skip("a mode 0 directory is readable here")
	}
	return path
}
