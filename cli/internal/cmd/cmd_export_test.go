package cmd

import (
	"io/fs"
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestWriteExport(t *testing.T) {
	path := filepath.Join(t.TempDir(), "d.yaml")
	tests := []struct {
		name       string
		path       string
		wantOut    string
		assertFile func(t *testing.T)
	}{
		{name: "no path prints the document", wantOut: "doc\n"},
		{
			name: "a path writes the file and prints nothing",
			path: path,
			assertFile: func(t *testing.T) {
				content, err := os.ReadFile(path)
				require.NoError(t, err)
				assert.Equal(t, "doc\n", string(content))
			},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Arrange
			out, written := newWriter(t, nil)

			// Act
			err := writeExport(out, "sample", []byte("doc\n"), tt.path)

			// Assert
			require.NoError(t, err)
			assert.Equal(t, tt.wantOut, written.String())
			if tt.assertFile != nil {
				tt.assertFile(t)
			}
		})
	}
}

func TestWriteExportRefuses(t *testing.T) {
	missing := filepath.Join(t.TempDir(), "out", "d.yaml")
	tests := []struct {
		name     string
		path     string
		writeErr error
		wantErr  error
		wantMsg  string
	}{
		{name: "a missing folder", path: missing, wantErr: fs.ErrNotExist, wantMsg: "write " + missing + ": open " + missing + ": no such file or directory"},
		{name: "an output that fails", writeErr: errWrite, wantErr: errWrite, wantMsg: "print sample: broken pipe"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Arrange
			out, _ := newWriter(t, tt.writeErr)

			// Act
			err := writeExport(out, "sample", []byte("doc\n"), tt.path)

			// Assert
			require.ErrorIs(t, err, tt.wantErr)
			assert.EqualError(t, err, tt.wantMsg)
		})
	}
}
