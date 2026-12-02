package github

import (
	"net/http"
	"testing"

	gh "github.com/google/go-github/v93/github"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestRepositoryProject(t *testing.T) {
	// Arrange
	f := newMockedGitHub(t)
	f.on("GET", "", http.StatusOK, map[string]any{"default_branch": "main"})
	r := NewRepository(f.client, openState(t))
	ctx := t.Context()

	// Act
	got, err := r.Project(ctx, "acme/web")

	// Assert
	require.NoError(t, err)
	assert.Equal(t, ctx, got)
	require.NotNil(t, r.state.project)
	assert.Equal(t, "main", r.state.project.GetDefaultBranch())
	assert.Equal(t, [2]string{testOwner, testName}, [2]string{r.state.owner, r.state.name})
}

func TestRepositoryProjectNotFound(t *testing.T) {
	// Arrange
	f := newMockedGitHub(t)
	f.on("GET", "", http.StatusNotFound, notFound)
	r := NewRepository(f.client, openState(t))
	ctx := t.Context()

	// Act
	got, err := r.Project(ctx, "acme/web")

	// Assert
	var response *gh.ErrorResponse
	require.ErrorAs(t, err, &response)
	assert.Equal(t, ctx, got)
	assert.Nil(t, r.state.project)
}

func TestRepositoryProjectRejectsAnInvalidName(t *testing.T) {
	tests := []struct {
		name    string
		project string
	}{
		{name: "no owner", project: "web"},
		{name: "a nested path", project: "acme/web/x"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Arrange
			// No route is set: the name is refused before calling GitHub.
			r := NewRepository(newMockedGitHub(t).client, openState(t))
			ctx := t.Context()

			// Act
			got, err := r.Project(ctx, tt.project)

			// Assert
			require.ErrorIs(t, err, errInvalidProject)
			assert.Equal(t, ctx, got)
			assert.Nil(t, r.state.project)
		})
	}
}
