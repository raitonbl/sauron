package gitlab

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"
	gl "gitlab.com/gitlab-org/api/client-go"
)

func TestRepositoryProject(t *testing.T) {
	tests := []struct {
		name        string
		project     *gl.Project
		err         error
		wantErr     error
		wantProject *gl.Project
	}{
		{name: "the project exists", project: testProject, wantProject: testProject},
		{name: "the project does not exist", err: gl.ErrNotFound, wantErr: gl.ErrNotFound},
		{name: "GitLab cannot be reached", err: errBoom, wantErr: errBoom},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Arrange
			tc := newMockedGitLab(t)
			tc.projects.On("GetProject", "group/x", (*gl.GetProjectOptions)(nil), mock.Anything).Return(tt.project, &gl.Response{}, tt.err).Once()
			api := NewRepository(tc.client, openState(t))
			ctx := t.Context()

			// Act
			got, err := api.Project(ctx, "group/x")

			// Assert
			require.ErrorIs(t, err, tt.wantErr)
			assert.Equal(t, ctx, got)
			assert.Equal(t, tt.wantProject, api.state.project)
		})
	}
}
