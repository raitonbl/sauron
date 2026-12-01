package usecase

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/raitonbl/sauron/cli/internal/app/config"
)

func TestListCollectionsUseCase(t *testing.T) {
	tests := []struct {
		name string
		req  ListCollectionsRequest
		want *ListCollectionsResult
	}{
		{
			name: "every directory, by name, with its feature files",
			want: &ListCollectionsResult{Items: []Collection{{Name: "billing", NumberOfFeatures: 2}, {Name: "deploy"}, {Name: "smoke", NumberOfFeatures: 1}}, Total: 3},
		},
		{name: "a page", req: ListCollectionsRequest{PageRequest: PageRequest{Offset: 1, Limit: 1}}, want: &ListCollectionsResult{Items: []Collection{{Name: "deploy"}}, Total: 3}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Arrange
			dir := t.TempDir()
			require.NoError(t, os.Mkdir(filepath.Join(dir, "deploy"), 0o750))
			writeFiles(t, dir, map[string]string{
				"billing/a.feature": "", "billing/b.feature": "", "billing/notes.txt": "", "billing/nested/c.feature": "",
				"smoke/a.feature": "", ".git/x.feature": "", "README.md": "",
			})
			discovery, _ := featureServices(t)
			uc := newListCollectionsUseCase(discovery, config.Configuration{Web: config.Web{WorkDirectory: dir}})

			// Act
			got, err := uc.Execute(t.Context(), tt.req)

			// Assert
			require.NoError(t, err)
			assert.Equal(t, tt.want, got)
		})
	}
}

func TestListCollectionsUseCaseWithNoWorkDirectory(t *testing.T) {
	// Arrange
	discovery, _ := featureServices(t)
	uc := newListCollectionsUseCase(discovery, config.Configuration{Web: config.Web{WorkDirectory: filepath.Join(t.TempDir(), "missing")}})

	// Act
	got, err := uc.Execute(t.Context(), ListCollectionsRequest{})

	// Assert
	assert.Nil(t, got)
	require.ErrorIs(t, err, os.ErrNotExist)
}
