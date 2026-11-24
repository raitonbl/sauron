package lifecycle

import (
	"errors"
	"fmt"

	"github.com/delfimarime/sauron/plugin-sdk/step"
)

var (
	ErrNoStartBranch = errors.New("no branch: the context names none")
	ErrNoCommit      = errors.New("no commit: the scenario has not pushed one")
	// The provider starts runs on a branch, and the branch moved on.
	ErrCommitNotHead = errors.New("the commit is no longer the head of its branch")
)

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
			return "", err
		}
	}
	if defaultBranch == "" {
		return "", fmt.Errorf("%s: %w", r.prefix, ErrNoStartBranch)
	}
	return defaultBranch, nil
}

func (r *Runs[ID, T]) StartCommit() (step.GitRef, error) {
	ref := r.GitRef()
	if ref.SHA == "" || ref.Branch == "" {
		return step.GitRef{}, fmt.Errorf("%s: %w", r.prefix, ErrNoCommit)
	}
	return ref, nil
}

func (r *Runs[ID, T]) CheckHead(id ID, got, want string) error {
	if got != want {
		return fmt.Errorf("%s: %w: run %v runs on %s, not %s", r.prefix, ErrCommitNotHead, id, got, want)
	}
	return nil
}
