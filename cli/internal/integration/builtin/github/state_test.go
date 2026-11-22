package github

import (
	"testing"

	gh "github.com/google/go-github/v93/github"
	"github.com/stretchr/testify/assert"
)

func TestStateRequireProject(t *testing.T) {
	project := &gh.Repository{ID: new(int64(7))}
	tests := []struct {
		name    string
		project *gh.Repository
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
