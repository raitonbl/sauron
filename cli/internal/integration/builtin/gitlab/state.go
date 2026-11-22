package gitlab

import (
	gl "gitlab.com/gitlab-org/api/client-go"

	"github.com/delfimarime/sauron/cli/internal/integration/service/lifecycle"
)

// State is what the GitLab repository and engine of one scenario keep beyond the
// shared State: the GitLab objects they read, and the undo of those they created.
type State struct {
	undo lifecycle.Undo
	// project is the project the Project sentence named; nil until it runs.
	project *gl.Project
	// iid is the IID of a pipeline, read once a jobs table checks how its jobs start.
	iid struct{ pipeline, iid int64 }
}

// requireProject returns the project the Project sentence named, or ErrNoProject
// before it runs.
func (s *State) requireProject() (*gl.Project, error) {
	if s.project == nil {
		return nil, ErrNoProject
	}
	return s.project, nil
}
