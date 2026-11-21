package gitlab

import (
	"errors"
	"testing"

	"github.com/delfimarime/hecate/cli/pkg/sdk/workflow"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	gl "gitlab.com/gitlab-org/api/client-go"
	gltest "gitlab.com/gitlab-org/api/client-go/testing"
	"go.uber.org/mock/gomock"
)

func TestRepositoryProject(t *testing.T) {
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
			api := NewRepository(tc.Client, workflow.NewState())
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
