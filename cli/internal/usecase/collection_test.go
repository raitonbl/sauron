package usecase

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestResolveCollection(t *testing.T) {
	tests := []struct {
		name     string
		arrange  func(t *testing.T, workDirectory string)
		given    string
		wantPath string
		want     *FieldError
	}{
		{name: "a directory of the work directory", given: "features", wantPath: "features"},
		{
			name: "a symlink to a directory inside the work directory",
			arrange: func(t *testing.T, workDirectory string) {
				require.NoError(t, os.Symlink("features", filepath.Join(workDirectory, "smoke")))
			},
			given: "smoke", wantPath: "smoke",
		},
		{name: "empty", given: "", want: &FieldError{Field: "collection", Code: CodeInvalidRequest, Reason: "is required"}},
		{name: "a slash", given: "features/gitlab", want: &FieldError{Field: "collection", Code: CodeInvalidRequest, Reason: reasonCollectionNotAName}},
		{name: "a backslash", given: `features\gitlab`, want: &FieldError{Field: "collection", Code: CodeInvalidRequest, Reason: reasonCollectionNotAName}},
		{name: "an absolute path", given: "/etc", want: &FieldError{Field: "collection", Code: CodeInvalidRequest, Reason: reasonCollectionNotAName}},
		{name: "dot", given: ".", want: &FieldError{Field: "collection", Code: CodeInvalidRequest, Reason: reasonCollectionNotAName}},
		{name: "dot dot", given: "..", want: &FieldError{Field: "collection", Code: CodeInvalidRequest, Reason: reasonCollectionNotAName}},
		{name: "missing", given: "smoke", want: &FieldError{Field: "collection", Code: CodePathNotFound, Reason: reasonCollectionNotFound}},
		{
			name: "a file",
			arrange: func(t *testing.T, workDirectory string) {
				require.NoError(t, os.WriteFile(filepath.Join(workDirectory, "notes.txt"), nil, 0o600))
			},
			given: "notes.txt", want: &FieldError{Field: "collection", Code: CodePathNotFound, Reason: reasonCollectionNotDir},
		},
		{
			name: "a symlink that leads outside the work directory",
			arrange: func(t *testing.T, workDirectory string) {
				require.NoError(t, os.Symlink(t.TempDir(), filepath.Join(workDirectory, "escape")))
			},
			given: "escape", want: &FieldError{Field: "collection", Code: CodePathNotFound, Reason: reasonCollectionUnreachable},
		},
		{
			name: "a relative symlink that climbs out of the work directory",
			arrange: func(t *testing.T, workDirectory string) {
				require.NoError(t, os.Symlink("..", filepath.Join(workDirectory, "up")))
			},
			given: "up", want: &FieldError{Field: "collection", Code: CodePathNotFound, Reason: reasonCollectionUnreachable},
		},
		{
			name: "a feature file symlink that leads outside the work directory",
			arrange: func(t *testing.T, workDirectory string) {
				secret := filepath.Join(t.TempDir(), "credentials")
				require.NoError(t, os.WriteFile(secret, nil, 0o600))
				require.NoError(t, os.Symlink(secret, filepath.Join(workDirectory, "features", "x.feature")))
			},
			given: "features", want: &FieldError{Field: "collection", Code: CodePathNotFound, Reason: reasonCollectionUnreachable},
		},
		{
			name: "a feature file symlink that stays inside the work directory",
			arrange: func(t *testing.T, workDirectory string) {
				require.NoError(t, os.WriteFile(filepath.Join(workDirectory, "shared.feature"), nil, 0o600))
				require.NoError(t, os.Symlink("../shared.feature", filepath.Join(workDirectory, "features", "x.feature")))
			},
			given: "features", wantPath: "features",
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
			got, refusal := resolveCollection(workDirectory, tt.given)

			// Assert
			assert.Equal(t, tt.want, refusal)
			if tt.want == nil {
				assert.Equal(t, filepath.Join(workDirectory, tt.wantPath), got)
			}
		})
	}
}

func TestResolveCollectionWithNoWorkDirectory(t *testing.T) {
	// Arrange
	workDirectory := filepath.Join(t.TempDir(), "missing")

	// Act
	got, refusal := resolveCollection(workDirectory, "features")

	// Assert
	assert.Empty(t, got)
	assert.Equal(t, &FieldError{Field: "collection", Code: CodePathNotFound, Reason: reasonCollectionUnreachable}, refusal)
}
