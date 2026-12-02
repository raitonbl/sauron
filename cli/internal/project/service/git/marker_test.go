package git

import (
	"io/fs"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestWriteMarker(t *testing.T) {
	full := Marker{URI: "git@host:team/repo.git", Ref: "main", SubPath: "suites/api", Description: "API", Tags: []string{"api", "smoke"}, AddedAt: time.Date(2026, 12, 1, 10, 0, 0, 0, time.UTC)}
	tests := []struct {
		name    string
		before  *Marker
		marker  Marker
		noGit   bool
		wantErr bool
	}{
		{name: "writes a new marker", marker: full},
		{name: "replaces a marker", before: &full, marker: Marker{URI: full.URI, Ref: "v2"}},
		{name: "fails without a .git folder", marker: full, noGit: true, wantErr: true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Arrange
			dir := t.TempDir()
			if !tt.noGit {
				require.NoError(t, os.Mkdir(filepath.Join(dir, ".git"), 0o750))
			}
			if tt.before != nil {
				require.NoError(t, WriteMarker(dir, *tt.before))
			}

			// Act
			err := WriteMarker(dir, tt.marker)

			// Assert
			if tt.wantErr {
				assert.Error(t, err)
				return
			}
			require.NoError(t, err)
			got, err := ReadMarker(dir)
			require.NoError(t, err)
			assert.Equal(t, tt.marker, got)
			entries, err := os.ReadDir(filepath.Join(dir, ".git"))
			require.NoError(t, err)
			require.Len(t, entries, 1, "no temporary file is left")
			assert.Equal(t, "sauron.json", entries[0].Name())
		})
	}
}

func TestReadMarker(t *testing.T) {
	tests := []struct {
		name     string
		content  *string
		noGit    bool
		want     Marker
		notExist bool
		wantErr  bool
	}{
		{name: "reads the marker", content: new(`{"uri":"https://host/r.git","ref":"main","subPath":"a"}`), want: Marker{URI: "https://host/r.git", Ref: "main", SubPath: "a"}},
		{name: "reads when it was added", content: new(`{"uri":"u","ref":"main","addedAt":"2026-12-01T10:00:00Z"}`), want: Marker{URI: "u", Ref: "main", AddedAt: time.Date(2026, 12, 1, 10, 0, 0, 0, time.UTC)}},
		{name: "a .git with no marker is not Sauron's", notExist: true},
		{name: "no .git at all", noGit: true, notExist: true},
		{name: "a malformed marker", content: new(`{"uri":`), wantErr: true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Arrange
			dir := t.TempDir()
			if !tt.noGit {
				require.NoError(t, os.Mkdir(filepath.Join(dir, ".git"), 0o750))
			}
			if tt.content != nil {
				require.NoError(t, os.WriteFile(filepath.Join(dir, ".git", "sauron.json"), []byte(*tt.content), 0o600))
			}

			// Act
			got, err := ReadMarker(dir)

			// Assert
			switch {
			case tt.notExist:
				assert.ErrorIs(t, err, fs.ErrNotExist)
			case tt.wantErr:
				assert.Error(t, err)
				assert.NotErrorIs(t, err, fs.ErrNotExist)
			default:
				require.NoError(t, err)
				assert.Equal(t, tt.want, got)
			}
		})
	}
}
