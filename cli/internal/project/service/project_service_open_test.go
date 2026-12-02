package service

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/raitonbl/sauron/cli/internal/app/config"
	execmodel "github.com/raitonbl/sauron/cli/internal/execution/model"
	execservice "github.com/raitonbl/sauron/cli/internal/execution/service"
)

func TestProjectServiceOpenAndCheckoutReadALocalProjectInPlace(t *testing.T) {
	opens := map[string]func(s *projectService, name string) (*execservice.ProjectSource, error){
		"Open": func(s *projectService, name string) (*execservice.ProjectSource, error) {
			return s.Open(t.Context(), name, "")
		},
		"Checkout": func(s *projectService, name string) (*execservice.ProjectSource, error) {
			return s.Checkout(t.Context(), name, "", t.TempDir())
		},
	}
	for method, open := range opens {
		t.Run(method, func(t *testing.T) {
			// Arrange
			home := arrangeProjects(t)
			s := newTestService(t, home, nil)

			// Act
			src, err := open(s, "alpha")

			// Assert
			require.NoError(t, err)
			assert.Equal(t, "alpha", src.Name)
			assert.Equal(t, execmodel.ProjectKindLocal, src.Kind)
			assert.Equal(t, filepath.Join(home, "projects", "alpha"), src.Path)
			assert.Equal(t, "the alpha project", src.Description)
			data, err := src.Root.ReadFile("a.feature")
			require.NoError(t, err)
			assert.Equal(t, "Feature: A\n", string(data))
			_, err = src.Root.ReadFile("../beta/e.feature")
			assert.Error(t, err, "the root cannot be left")
			require.NoError(t, src.Close())
			_, err = src.Root.Stat(".")
			assert.Error(t, err, "Close closes the root")
		})
	}
}

func TestProjectServiceOpenRefuses(t *testing.T) {
	tests := []struct {
		name    string
		project string
		wantErr error
	}{
		{name: "an unknown project", project: "missing", wantErr: execservice.ErrProjectNotFound},
		{name: "a folder without an index", project: "nofile", wantErr: execservice.ErrProjectNotFound},
		{name: "a path", project: "../projects/alpha", wantErr: execservice.ErrProjectNotFound},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Arrange
			s := newTestService(t, arrangeProjects(t), nil)

			// Act
			opened, errOpen := s.Open(t.Context(), tt.project, "")
			checkedOut, errCheckout := s.Checkout(t.Context(), tt.project, "", t.TempDir())

			// Assert
			assert.ErrorIs(t, errOpen, tt.wantErr)
			assert.ErrorIs(t, errCheckout, tt.wantErr)
			assert.Nil(t, opened)
			assert.Nil(t, checkedOut)
		})
	}
}

func TestOpenLocal(t *testing.T) {
	tests := []struct {
		name  string
		files map[string]string
		path  string
		check func(t *testing.T, dir string, src *execservice.ProjectSource)
	}{
		{
			name:  "a folder with no index",
			files: map[string]string{"suite/a.feature": "Feature: A\n"},
			path:  "suite",
			check: func(t *testing.T, dir string, src *execservice.ProjectSource) {
				assert.Equal(t, "suite", src.Name)
				assert.Equal(t, filepath.Join(dir, "suite"), src.Path)
				assert.Equal(t, execmodel.ProjectKindLocal, src.Kind)
				assert.Empty(t, src.IndexFile)
				assert.Nil(t, src.Problems)
			},
		},
		{
			name:  "a folder with an index and a values file",
			files: map[string]string{"suite/a.feature": "Feature: A\n", "suite/index.yaml": "description: d\n", "suite/values.yaml": "k: v\n"},
			path:  "suite",
			check: func(t *testing.T, _ string, src *execservice.ProjectSource) {
				assert.Equal(t, "index.yaml", src.IndexFile)
				assert.Equal(t, "values.yaml", src.ValuesFile)
			},
		},
		{
			name:  "a feature file: its folder, with no name and no index read",
			files: map[string]string{"suite/a.feature": "Feature: A\n", "suite/index.yaml": "description: d\n"},
			path:  "suite/a.feature",
			check: func(t *testing.T, dir string, src *execservice.ProjectSource) {
				assert.Empty(t, src.Name)
				assert.Equal(t, filepath.Join(dir, "suite"), src.Path)
				assert.Empty(t, src.IndexFile)
				_, err := src.Root.Stat("a.feature")
				assert.NoError(t, err)
			},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Arrange
			dir := t.TempDir()
			writeFiles(t, dir, tt.files)

			// Act
			src, err := OpenLocal(filepath.Join(dir, filepath.FromSlash(tt.path)), config.Configuration{})

			// Assert
			require.NoError(t, err)
			t.Cleanup(func() { _ = src.Close() })
			tt.check(t, dir, src)
		})
	}
}

func TestOpenLocalRefuses(t *testing.T) {
	// Arrange
	dir := t.TempDir()

	// Act
	src, err := OpenLocal(filepath.Join(dir, "missing"), config.Configuration{})

	// Assert
	assert.ErrorIs(t, err, os.ErrNotExist)
	assert.Nil(t, src)
}
