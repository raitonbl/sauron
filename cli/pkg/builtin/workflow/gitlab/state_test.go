package gitlab

import (
	"testing"

	"github.com/stretchr/testify/assert"
	gl "gitlab.com/gitlab-org/api/client-go"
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

func TestStateStaged(t *testing.T) {
	readme := &gl.CommitActionOptions{Action: gl.Ptr(gl.FileCreate), FilePath: gl.Ptr("README.md")}
	pkg := &gl.CommitActionOptions{Action: gl.Ptr(gl.FileUpdate), FilePath: gl.Ptr("package.json")}
	readme2 := &gl.CommitActionOptions{Action: gl.Ptr(gl.FileCreate), FilePath: gl.Ptr("README.md"), Content: gl.Ptr("v2")}
	tests := []struct {
		name  string
		setup func(*State)
		want  []*gl.CommitActionOptions
	}{
		{"nothing staged", func(*State) {}, nil},
		{"changes keep their order", func(s *State) { s.withCommit(readme); s.withCommit(pkg) }, []*gl.CommitActionOptions{readme, pkg}},
		{"clearing forgets them", func(s *State) { s.withCommit(readme); s.Clear() }, nil},
		{"staging after clearing starts again", func(s *State) { s.withCommit(readme); s.Clear(); s.withCommit(pkg) }, []*gl.CommitActionOptions{pkg}},
		{"a change to a staged file replaces it in place", func(s *State) { s.withCommit(readme); s.withCommit(pkg); s.withCommit(readme2) }, []*gl.CommitActionOptions{readme2, pkg}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Arrange
			s := &State{}
			tt.setup(s)

			// Act
			got := s.Commits()

			// Assert
			assert.Equal(t, tt.want, got)
		})
	}
}

func TestStateStagedIsACopy(t *testing.T) {
	// Arrange
	s := &State{}
	s.withCommit(&gl.CommitActionOptions{FilePath: gl.Ptr("a")})

	// Act
	s.Commits()[0] = nil

	// Assert
	assert.NotNil(t, s.Commits()[0])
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

func TestStateStagedFile(t *testing.T) {
	tests := []struct {
		name string
		path string
		want *gl.CommitActionOptions
	}{
		{"a staged file", "README.md", &gl.CommitActionOptions{FilePath: gl.Ptr("README.md"), Content: gl.Ptr("hi")}},
		{"a file not staged", "VERSION", nil},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Arrange
			s := &State{}
			s.withCommit(&gl.CommitActionOptions{FilePath: gl.Ptr("README.md"), Content: gl.Ptr("hi")})

			// Act
			got := s.staged(tt.path)

			// Assert
			assert.Equal(t, tt.want, got)
			if got != nil {
				got.Content = gl.Ptr("changed")
				assert.Equal(t, "hi", *s.Commits()[0].Content, "staged returns a copy")
			}
		})
	}
}
