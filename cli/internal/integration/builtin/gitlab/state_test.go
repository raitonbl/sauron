package gitlab

import (
	"testing"

	"github.com/stretchr/testify/assert"
	gl "gitlab.com/gitlab-org/api/client-go"
)

func TestStateRequireProject(t *testing.T) {
	project := &gl.Project{ID: 7}
	tests := []struct {
		name    string
		project *gl.Project
		wantErr error
	}{
		{name: "no project yet", wantErr: ErrNoProject},
		{name: "the project is named", project: project},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Arrange
			s := &State{project: tt.project}

			// Act
			got, err := s.requireProject()

			// Assert
			assert.ErrorIs(t, err, tt.wantErr)
			assert.Same(t, tt.project, got)
		})
	}
}
