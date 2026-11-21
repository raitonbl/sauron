package gitlab

import (
	"context"
	"errors"
	"testing"
	"testing/synctest"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	gl "gitlab.com/gitlab-org/api/client-go"
	gltest "gitlab.com/gitlab-org/api/client-go/testing"
	"go.uber.org/mock/gomock"
)

var testProject = &gl.Project{ID: 7, PathWithNamespace: "group/x"}

const testPipeline int64 = 901

// newWorkflowAPI returns a GitlabAPI whose scenario named testProject and created
// testPipeline, and the mocks behind it.
func newWorkflowAPI(t *testing.T) (*GitlabAPI, *gltest.TestClient) {
	tc := gltest.NewTestClient(t)
	api := New(tc.Client)
	api.state.project = testProject
	api.state.pipeline = testPipeline
	return api, tc
}

// inBubble runs f on a fake clock, with a ctx that ends after timeout, so watches
// finish at once.
func inBubble(t *testing.T, timeout time.Duration, f func(t *testing.T, ctx context.Context)) {
	t.Helper()
	synctest.Test(t, func(t *testing.T) {
		ctx, cancel := context.WithTimeout(t.Context(), timeout)
		defer cancel()
		f(t, ctx)
	})
}

func TestGitlabAPIProject(t *testing.T) {
	errDown := errors.New("connection refused")
	tests := []struct {
		name        string
		project     *gl.Project
		err         error
		wantErr     error
		wantProject *gl.Project
	}{
		{name: "the project exists", project: testProject, wantProject: testProject},
		{name: "the project does not exist", err: gl.ErrNotFound, wantErr: gl.ErrNotFound},
		{name: "GitLab cannot be reached", err: errDown, wantErr: errDown},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Arrange
			tc := gltest.NewTestClient(t)
			tc.MockProjects.EXPECT().GetProject("group/x", nil, gomock.Any()).Return(tt.project, &gl.Response{}, tt.err)
			api := New(tc.Client)
			ctx := t.Context()

			// Act
			got, err := api.Project(ctx, "group/x", "internal-gitlab")

			// Assert
			require.ErrorIs(t, err, tt.wantErr)
			assert.Equal(t, ctx, got)
			assert.Equal(t, tt.wantProject, api.state.project)
		})
	}
}
