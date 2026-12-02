package github

import (
	gh "github.com/google/go-github/v93/github"

	"github.com/raitonbl/sauron/cli/internal/execution/integration/service/lifecycle"
)

type state struct {
	undo        lifecycle.UndoStack
	owner, name string
	// nil until the Project sentence runs.
	project *gh.Repository
}

func (s *state) requireProject() (*gh.Repository, error) {
	if s.project == nil {
		return nil, errNoProject
	}
	return s.project, nil
}
