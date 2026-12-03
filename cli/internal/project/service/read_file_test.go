package service

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	execservice "github.com/raitonbl/sauron/cli/internal/execution/service"
)

func TestProjectServiceReadFile(t *testing.T) {
	tests := []struct {
		name    string
		project string
		file    string
		want    string
		wantErr error
	}{
		{name: "a feature file", project: "alpha", file: "a.feature", want: "Feature: A\n"},
		{name: "the index", project: "alpha", file: "index.yaml", want: "name: Alpha\ndescription: the alpha project\ntags: [smoke, api]\n"},
		{name: "1 MiB", project: "big", file: "limit.feature", want: strings.Repeat("a", 1<<20)},
		{name: "over 1 MiB", project: "big", file: "large.feature", wantErr: ErrFileTooLarge},
		{name: "missing", project: "alpha", file: "missing.feature", wantErr: os.ErrNotExist},
		{name: "a directory", project: "big", file: "folder.feature", wantErr: os.ErrNotExist},
		{name: "a file a run does not read", project: "big", file: "notes.txt", wantErr: os.ErrNotExist},
		{name: "a file of a subfolder", project: "alpha", file: "nested/d.feature", wantErr: os.ErrNotExist},
		{name: "a parent", project: "alpha", file: "../beta/e.feature", wantErr: os.ErrNotExist},
		{name: "an absolute path", project: "alpha", file: "/etc/passwd", wantErr: os.ErrNotExist},
		{name: "a link out of the project", project: "big", file: "escape.feature", wantErr: ErrFileUnreadable},
		{name: "an unknown project", project: "missing", file: "a.feature", wantErr: execservice.ErrProjectNotFound},
		{name: "a folder with no index", project: "nofile", file: "a.feature", wantErr: execservice.ErrProjectNotFound},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Arrange
			home := arrangeProjects(t)
			projects := filepath.Join(home, "projects")
			writeFiles(t, projects, map[string]string{
				"big/index.yaml":    "description: big\n",
				"big/limit.feature": strings.Repeat("a", 1<<20),
				"big/large.feature": strings.Repeat("a", 1<<20+1),
				"big/notes.txt":     "not a project file\n",
				"alpha/../x/y.txt":  "unused",
			})
			require.NoError(t, os.Mkdir(filepath.Join(projects, "big", "folder.feature"), 0o750))
			secret := filepath.Join(t.TempDir(), "x.feature")
			require.NoError(t, os.WriteFile(secret, []byte("Feature: out\n"), 0o600))
			require.NoError(t, os.Symlink(secret, filepath.Join(projects, "big", "escape.feature")))
			s := newTestService(t, home, nil)

			// Act
			got, err := s.ReadFile(t.Context(), tt.project, "", tt.file)

			// Assert
			if tt.wantErr != nil {
				assert.ErrorIs(t, err, tt.wantErr)
				assert.Nil(t, got)
				return
			}
			require.NoError(t, err)
			assert.Equal(t, tt.want, string(got))
		})
	}
}
