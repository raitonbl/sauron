package github

import (
	"net/http"
	"testing"

	gh "github.com/google/go-github/v93/github"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/delfimarime/hecate/cli/pkg/sdk/workflow"
)

func TestRepositoryProject(t *testing.T) {
	tests := []struct {
		name         string
		project      string
		status       int
		wantErr      error
		wantNotFound bool
		wantRead     bool
	}{
		{name: "the repository exists", project: "acme/web", status: http.StatusOK, wantRead: true},
		{name: "it does not exist", project: "acme/web", status: http.StatusNotFound, wantNotFound: true},
		{name: "no owner", project: "web", wantErr: ErrInvalidProject},
		{name: "a nested path", project: "acme/web/x", wantErr: ErrInvalidProject},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Arrange
			f := newFake(t)
			if tt.status != 0 {
				f.on("GET", "", tt.status, map[string]any{"default_branch": "main"})
			}
			r := NewRepository(f.client, workflow.NewState())
			ctx := t.Context()

			// Act
			got, err := r.Project(ctx, tt.project)

			// Assert
			if tt.wantNotFound {
				var notFound *gh.ErrorResponse
				require.ErrorAs(t, err, &notFound)
			} else {
				require.ErrorIs(t, err, tt.wantErr)
			}
			assert.Equal(t, ctx, got)
			assert.Equal(t, tt.wantRead, r.state.project != nil)
			if tt.wantRead {
				assert.Equal(t, "main", r.state.project.GetDefaultBranch())
				assert.Equal(t, [2]string{testOwner, testName}, [2]string{r.state.owner, r.state.name})
			}
		})
	}
}
