package github

import (
	gh "github.com/google/go-github/v93/github"

	"github.com/delfimarime/sauron/cli/internal/integration/service/lifecycle"
)

type state struct {
	undo lifecycle.Undo
	// project is nil until the Project sentence runs.
	owner, name string
	project     *gh.Repository
}

func (s *state) requireProject() (*gh.Repository, error) {
	if s.project == nil {
		return nil, ErrNoProject
	}
	return s.project, nil
}
