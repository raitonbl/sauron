package gitlab

import (
	"testing"

	"github.com/stretchr/testify/assert"
)

var (
	branch   = Resource{Kind: KindBranch, Project: 7, Ref: "hecate/feature-1"}
	mr       = Resource{Kind: KindMergeRequest, Project: 7, ID: 12}
	pipeline = Resource{Kind: KindPipeline, Project: 7, ID: 901}
	commit   = Resource{Kind: KindCommit, Project: 7, Ref: "4f2a9c1"}
)

func TestResourceRemovable(t *testing.T) {
	tests := []struct {
		name     string
		resource Resource
		want     bool
	}{
		{"a branch", branch, true},
		{"a merge request", mr, true},
		{"a pipeline", pipeline, true},
		{"a commit on an existing branch", commit, false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Arrange
			r := tt.resource

			// Act
			got := r.Removable()

			// Assert
			assert.Equal(t, tt.want, got)
		})
	}
}

func TestStateCreated(t *testing.T) {
	tests := []struct {
		name     string
		recorded []Resource
		want     []Resource
	}{
		{"nothing created", nil, nil},
		{"objects keep the order they were created in", []Resource{branch, commit, mr, pipeline}, []Resource{branch, commit, mr, pipeline}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Arrange
			s := &State{}
			for _, r := range tt.recorded {
				s.withResource(r)
			}

			// Act
			got := s.Resources()

			// Assert
			assert.Equal(t, tt.want, got)
		})
	}
}
