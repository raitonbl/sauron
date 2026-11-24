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
			s := &state{project: tt.project}

			// Act
			got, err := s.requireProject()

			// Assert
			assert.ErrorIs(t, err, tt.wantErr)
			assert.Same(t, tt.project, got)
		})
	}
}

func TestAdaptersRequireTheProject(t *testing.T) {
	requireOfHost := func(t *testing.T, project *gh.Repository) error {
		r, _ := newRepository(t)
		r.state.project = project
		return host{r}.Require()
	}
	requireOfFinder := func(t *testing.T, project *gh.Repository) error {
		e, _ := newEngine(t)
		e.state.project = project
		return finder{e}.Require()
	}
	project := &gh.Repository{ID: new(int64(7))}
	tests := []struct {
		name    string
		require func(*testing.T, *gh.Repository) error
		project *gh.Repository
		wantErr error
	}{
		{name: "the host, the project is named", require: requireOfHost, project: project},
		{name: "the host, no project yet", require: requireOfHost, wantErr: ErrNoProject},
		{name: "the finder, the project is named", require: requireOfFinder, project: project},
		{name: "the finder, no project yet", require: requireOfFinder, wantErr: ErrNoProject},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Arrange
			project := tt.project

			// Act
			err := tt.require(t, project)

			// Assert
			assert.ErrorIs(t, err, tt.wantErr)
		})
	}
}
