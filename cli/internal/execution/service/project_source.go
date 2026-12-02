package service

import (
	"context"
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

// Implemented by project's service. Checkout runs under the project's lock (ExecutionSpec.Open), so neither method
// calls the ExecutionService: that would deadlock.
type ProjectResolver interface {
	// Opens name, a project of home, to read before an execution. A Git project's clone must be at commit
	// (ErrCommitChanged otherwise); commit "" reads it at its current HEAD, which Commit then reports.
	Open(ctx context.Context, name, commit string) (*ProjectSource, error)
	// Opens name to run. A Git project gets a worktree at commit in <dir>/worktree, which outlives Close and is
	// deleted with dir; a local project's folder is read in place, with no copy, and dir is unused.
	Checkout(ctx context.Context, name, commit, dir string) (*ProjectSource, error)
}

var (
	ErrProjectNotFound = errors.New("service: no such project")
	ErrProjectRunning  = errors.New("service: an execution of the project runs")
	ErrCommitChanged   = errors.New("service: the project was fetched again: its clone is no longer at that commit")
)
