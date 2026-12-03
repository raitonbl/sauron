package fs

import (
	"io/fs"
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestWriteFileAtomic(t *testing.T) {
	tests := []struct {
		name     string
		existing []byte
		perm     fs.FileMode
	}{
		{name: "a new file", perm: 0o644},
		{name: "over a file", existing: []byte("old"), perm: 0o600},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Arrange
			dir := t.TempDir()
			path := filepath.Join(dir, "a.json")
			if tt.existing != nil {
				require.NoError(t, os.WriteFile(path, tt.existing, 0o600))
			}

			// Act
			err := WriteFileAtomic(path, []byte("new"), tt.perm)

			// Assert
			require.NoError(t, err)
			got, err := os.ReadFile(path)
			require.NoError(t, err)
			assert.Equal(t, "new", string(got))
			info, err := os.Stat(path)
			require.NoError(t, err)
			assert.Equal(t, tt.perm, info.Mode().Perm())
			entries, err := os.ReadDir(dir)
			require.NoError(t, err)
			assert.Len(t, entries, 1, "no temporary file is left")
		})
	}
}

func TestWriteFileAtomicNeedsTheFolder(t *testing.T) {
	// Arrange
	path := filepath.Join(t.TempDir(), "absent", "a.json")

	// Act
	err := WriteFileAtomic(path, []byte("new"), 0o600)

	// Assert
	require.ErrorIs(t, err, fs.ErrNotExist)
}
