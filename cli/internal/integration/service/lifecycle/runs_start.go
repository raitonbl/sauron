package lifecycle

import (
	"errors"
	"fmt"

	"github.com/delfimarime/sauron/plugin-sdk/step"
)

var (
	// ErrNoStartBranch is returned by a start on the branch when there is no branch to
	// start on: the context names none and the provider has no default.
	ErrNoStartBranch = errors.New("no branch: the context names none")
	// ErrNoCommit is returned by a start on the commit before the scenario made one.
	ErrNoCommit = errors.New("no commit: the scenario has not pushed one")
	// ErrCommitNotHead is returned when a run started on the commit runs on another
	// one: the provider starts runs on a branch, and the branch moved on.
	ErrCommitNotHead = errors.New("the commit is no longer the head of its branch")
)

// PendingBranch is the repository side a start on the branch asks: whether the branch in
// context, when it is a new one, has been created. Worktree is one.
type PendingBranch interface {
	RequireBranchCreated() error
}

// StartBranch returns the branch a start on the branch runs on: the one the
// repository recorded; else defaultBranch, unless tree has a new branch it has not
// created yet. With no defaultBranch, as for an engine that knows no repository (tree
// nil), it is ErrNoStartBranch.
func (r *Runs[ID, T]) StartBranch(tree PendingBranch, defaultBranch string) (string, error) {
	if ref := r.GitRef(); ref.Branch != "" {
		return ref.Branch, nil
	}
	if tree != nil {
		if err := tree.RequireBranchCreated(); err != nil {
			return "", err //nolint:wrapcheck // the worktree's own error, already prefixed
		}
	}
	if defaultBranch == "" {
		return "", fmt.Errorf("%s: %w", r.cfg.Prefix, ErrNoStartBranch)
	}
	return defaultBranch, nil
}

// StartCommit returns the commit a start on the commit runs on, with its branch: the
// one the repository pushed.
func (r *Runs[ID, T]) StartCommit() (step.GitRef, error) {
	ref := r.GitRef()
	if ref.SHA == "" || ref.Branch == "" {
		return step.GitRef{}, fmt.Errorf("%s: %w", r.cfg.Prefix, ErrNoCommit)
	}
	return ref, nil
}

// CheckHead fails when run id, started on the branch of commit want, runs on another
// commit, got.
func (r *Runs[ID, T]) CheckHead(id ID, got, want string) error {
	if got != want {
		return fmt.Errorf("%s: %w: run %v runs on %s, not %s", r.cfg.Prefix, ErrCommitNotHead, id, got, want)
	}
	return nil
}
