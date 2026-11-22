package github

import (
	gh "github.com/google/go-github/v93/github"

	"github.com/delfimarime/sauron/cli/internal/integration/service/lifecycle"
)

// State is what the GitHub repository and engine of one scenario keep beyond the
// shared State: the GitHub objects they read, and the undo of those they created.
type State struct {
	undo lifecycle.Undo
	// owner and name are the repository the Project sentence named; project is nil
	// until it runs.
	owner, name string
	project     *gh.Repository
}

// requireProject returns the project the Project sentence named, or ErrNoProject
// before it runs.
func (s *State) requireProject() (*gh.Repository, error) {
	if s.project == nil {
		return nil, ErrNoProject
	}
	return s.project, nil
}
