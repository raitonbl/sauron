package runs

import (
	"errors"
	"fmt"

	"github.com/delfimarime/hecate/cli/pkg/sdk/workflow"
)

var (
	// ErrNoBranch is returned by a start on the branch when there is no branch to start
	// on: the context names none and the provider has no default.
	ErrNoBranch = errors.New("no branch: the context names none")
	// ErrNoCommit is returned by a start on the commit before the scenario made one.
	ErrNoCommit = errors.New("no commit: the scenario has not pushed one")
	// ErrCommitNotHead is returned when a run started on the commit runs on another
	// one: the provider starts runs on a branch, and the branch moved on.
	ErrCommitNotHead = errors.New("the commit is no longer the head of its branch")
)

// Pending is the repository side a start on the branch asks: whether the branch in
// context, when it is a new one, has been created. worktree.Worktree is one.
type Pending interface {
	RequireBranchCreated() error
}

// StartBranch returns the branch a start on the branch runs on: the one the
// repository recorded; else defaultBranch, unless tree has a new branch it has not
// created yet. With no defaultBranch, as for an engine that knows no repository (tree
// nil), it is ErrNoBranch.
func (r Tracker[ID, T]) StartBranch(tree Pending, defaultBranch string) (string, error) {
	ref, err := r.GitRef()
	switch {
	case err != nil:
		return "", err
	case ref.Branch != "":
		return ref.Branch, nil
	}
	if tree != nil {
		if err := tree.RequireBranchCreated(); err != nil {
			return "", err //nolint:wrapcheck // the worktree's own error, already prefixed
		}
	}
	if defaultBranch == "" {
		return "", fmt.Errorf("%s: %w", r.cfg.Prefix, ErrNoBranch)
	}
	return defaultBranch, nil
}

// StartCommit returns the commit a start on the commit runs on, with its branch: the
// one the repository pushed.
func (r Tracker[ID, T]) StartCommit() (workflow.GitRef, error) {
	ref, err := r.GitRef()
	switch {
	case err != nil:
		return workflow.GitRef{}, err
	case ref.SHA == "" || ref.Branch == "":
		return workflow.GitRef{}, fmt.Errorf("%s: %w", r.cfg.Prefix, ErrNoCommit)
	default:
		return ref, nil
	}
}

// CheckHead fails when run id, started on the branch of commit want, runs on another
// commit, got.
func (r Tracker[ID, T]) CheckHead(id ID, got, want string) error {
	if got != want {
		return fmt.Errorf("%s: %w: run %v runs on %s, not %s", r.cfg.Prefix, ErrCommitNotHead, id, got, want)
	}
	return nil
}
