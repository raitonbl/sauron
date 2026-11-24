package gitlab

import (
	gl "gitlab.com/gitlab-org/api/client-go"

	"github.com/delfimarime/sauron/cli/internal/integration/service/lifecycle"
)

type state struct {
	undo    lifecycle.Undo
	project *gl.Project
	// pipelineIID is the IID of a pipeline, read once a jobs table checks how its jobs start.
	pipelineIID struct{ pipeline, iid int64 }
}

func (s *state) requireProject() (*gl.Project, error) {
	if s.project == nil {
		return nil, ErrNoProject
	}
	return s.project, nil
}
