package gitlab

import (
	gl "gitlab.com/gitlab-org/api/client-go"

	"github.com/raitonbl/sauron/cli/internal/execution/integration/service/lifecycle"
)

type state struct {
	undo    lifecycle.UndoStack
	project *gl.Project
	// Read once per pipeline, when a jobs table checks how its jobs start.
	cachedPipelineIID struct{ pipeline, iid int64 }
}

func (s *state) requireProject() (*gl.Project, error) {
	if s.project == nil {
		return nil, errNoProject
	}
	return s.project, nil
}
