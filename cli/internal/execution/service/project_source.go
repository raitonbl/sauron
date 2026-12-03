package service

import (
	"errors"
	"os"
	"sync"

	"github.com/raitonbl/sauron/cli/internal/execution/model"
)

// What a run or a validation reads. Every read of the project goes through Root, which no separator, `..` or symbolic
// link can leave; nothing in execution writes through it.
type ProjectSource struct {
	model.Project
	// The project's folder, or a Git project's sub-path at Commit, opened through the clone's own root.
	Root    *os.Root
	release func() error
	once    sync.Once
	err     error
}

// release removes what opening made beyond root (a temporary clone, a command-line worktree); nil when nothing.
func NewProjectSource(p model.Project, root *os.Root, release func() error) *ProjectSource {
	return &ProjectSource{Project: p, Root: root, release: release}
}

// Closes Root, then runs release; later calls return the first call's error.
func (s *ProjectSource) Close() error {
	s.once.Do(func() {
		var errs []error
		if s.Root != nil {
			errs = append(errs, s.Root.Close())
		}
		if s.release != nil {
			errs = append(errs, s.release())
		}
		s.err = errors.Join(errs...)
	})
	return s.err
}
