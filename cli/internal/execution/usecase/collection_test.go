package usecase

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	appusecase "github.com/raitonbl/sauron/cli/internal/app/usecase"
)

func TestResolveCollection(t *testing.T) {
	tests := []struct {
		name     string
		arrange  func(t *testing.T, workDirectory string)
		given    string
		wantPath string
		want     *appusecase.FieldError
	}{
		{name: "a directory of the work directory", given: "features", wantPath: "features"},
		{
			name: "a symlink to a directory inside the work directory",
			arrange: func(t *testing.T, workDirectory string) {
				require.NoError(t, os.Symlink("features", filepath.Join(workDirectory, "smoke")))
			},
			given: "smoke", wantPath: "smoke",
		},
		{name: "empty", given: "", want: &appusecase.FieldError{Field: "project", Code: appusecase.CodeInvalidRequest, Reason: "is required"}},
		{name: "a slash", given: "features/gitlab", want: &appusecase.FieldError{Field: "project", Code: appusecase.CodeInvalidRequest, Reason: reasonCollectionNotAName}},
		{name: "a backslash", given: `features\gitlab`, want: &appusecase.FieldError{Field: "project", Code: appusecase.CodeInvalidRequest, Reason: reasonCollectionNotAName}},
		{name: "an absolute path", given: "/etc", want: &appusecase.FieldError{Field: "project", Code: appusecase.CodeInvalidRequest, Reason: reasonCollectionNotAName}},
		{name: "dot", given: ".", want: &appusecase.FieldError{Field: "project", Code: appusecase.CodeInvalidRequest, Reason: reasonCollectionNotAName}},
		{name: "dot dot", given: "..", want: &appusecase.FieldError{Field: "project", Code: appusecase.CodeInvalidRequest, Reason: reasonCollectionNotAName}},
		{name: "missing", given: "smoke", want: &appusecase.FieldError{Field: "project", Code: appusecase.CodePathNotFound, Reason: reasonCollectionNotFound}},
		{
			name: "a file",
			arrange: func(t *testing.T, workDirectory string) {
				require.NoError(t, os.WriteFile(filepath.Join(workDirectory, "notes.txt"), nil, 0o600))
			},
			given: "notes.txt", want: &appusecase.FieldError{Field: "project", Code: appusecase.CodePathNotFound, Reason: reasonCollectionNotDir},
		},
		{
			name: "a symlink that leads outside the work directory",
			arrange: func(t *testing.T, workDirectory string) {
				require.NoError(t, os.Symlink(t.TempDir(), filepath.Join(workDirectory, "escape")))
			},
			given: "escape", want: &appusecase.FieldError{Field: "project", Code: appusecase.CodePathNotFound, Reason: reasonCollectionUnreachable},
		},
		{
			name: "a relative symlink that climbs out of the work directory",
			arrange: func(t *testing.T, workDirectory string) {
				require.NoError(t, os.Symlink("..", filepath.Join(workDirectory, "up")))
			},
			given: "up", want: &appusecase.FieldError{Field: "project", Code: appusecase.CodePathNotFound, Reason: reasonCollectionUnreachable},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Arrange
			workDirectory := newWorkDirectory(t)
			if tt.arrange != nil {
				tt.arrange(t, workDirectory)
			}

			// Act
			root, got, refusal := resolveCollection(workDirectory, tt.given)

			// Assert
			assert.Equal(t, tt.want, refusal)
			if tt.want == nil {
				require.NotNil(t, root)
				assert.Equal(t, workDirectory, root.Name())
				assert.NoError(t, root.Close())
				assert.Equal(t, filepath.Join(workDirectory, tt.wantPath), got)
			}
		})
	}
}

func TestResolveCollectionWithNoWorkDirectory(t *testing.T) {
	// Arrange
	workDirectory := filepath.Join(t.TempDir(), "missing")

	// Act
	root, got, refusal := resolveCollection(workDirectory, "features")

	// Assert
	assert.Nil(t, root)
	assert.Empty(t, got)
	assert.Equal(t, &appusecase.FieldError{Field: "project", Code: appusecase.CodePathNotFound, Reason: reasonCollectionUnreachable}, refusal)
}
