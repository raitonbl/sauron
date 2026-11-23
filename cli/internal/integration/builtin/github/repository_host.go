package github

import (
	"context"
	"fmt"

	gh "github.com/google/go-github/v93/github"

	"github.com/delfimarime/sauron/cli/internal/integration/service/lifecycle"
)

// host carries out the repository sentences' calls on GitHub, for the worktree. A
// pull request plays the merge request. Branches are read as Git refs, whose missing
// ones GitHub answers with a 404.
type host struct {
	r *Repository
}

func (h host) Require() error {
	_, err := h.r.state.requireProject()
	return err
}

func (h host) BranchExists(ctx context.Context, name string) (bool, error) {
	_, resp, err := h.r.client.Git.GetRef(ctx, h.r.state.owner, h.r.state.name, "heads/"+name)
	switch {
	case err == nil:
		return true, nil
	case isNotFound(resp, err):
		return false, nil
	default:
		return false, fmt.Errorf("github: branch %q: %w", name, err)
	}
}

func (h host) MergeRequest(ctx context.Context, id int64) (lifecycle.MergeRequest, error) {
	pr, _, err := h.r.client.PullRequests.Get(ctx, h.r.state.owner, h.r.state.name, int(id))
	if err != nil {
		return lifecycle.MergeRequest{}, fmt.Errorf("github: pull request #%d: %w", id, err)
	}
	return toMergeRequest(pr), nil
}

func (h host) OpenMergeRequest(ctx context.Context, source, target string) (lifecycle.MergeRequest, error) {
	body := gh.CreatePullRequest{Title: new(lifecycle.MergeRequestTitle(source, target)), Head: source, Base: target}
	pr, _, err := h.r.client.PullRequests.Create(ctx, h.r.state.owner, h.r.state.name, body)
	if err != nil {
		return lifecycle.MergeRequest{}, fmt.Errorf("github: pull request from %q into %q: %w", source, target, err)
	}
	h.r.state.undo.PushMergeRequest(h.closePullRequest(h.r.state.owner, h.r.state.name, pr.GetNumber()))
	return toMergeRequest(pr), nil
}

// closePullRequest is the undo of opening pull request number of owner/name.
func (h host) closePullRequest(owner, name string, number int) func(context.Context) error {
	return func(ctx context.Context) error {
		if _, _, err := h.r.client.PullRequests.Edit(ctx, owner, name, number, &gh.PullRequest{State: new("closed")}); err != nil {
			return fmt.Errorf("github: close pull request #%d: %w", number, err)
		}
		return nil
	}
}

func (h host) Read(ctx context.Context, path, ref string) (lifecycle.File, error) {
	f, _, resp, err := h.r.client.Repositories.GetContents(ctx, h.r.state.owner, h.r.state.name, path, &gh.RepositoryContentGetOptions{Ref: ref})
	if isNotFound(resp, err) {
		return lifecycle.File{}, fmt.Errorf("file %q on %q: %w", path, ref, lifecycle.ErrFileNotFound)
	}
	if err != nil {
		return lifecycle.File{}, fmt.Errorf("file %q on %q: %w", path, ref, err)
	}
	if f == nil {
		return lifecycle.File{}, fmt.Errorf("file %q on %q: %w", path, ref, lifecycle.ErrNotAFile)
	}
	content, err := f.GetContent()
	if err != nil {
		return lifecycle.File{}, fmt.Errorf("file %q on %q: %w", path, ref, err)
	}
	return lifecycle.File{Exists: true, Content: content}, nil
}

// Commit makes the commit through Git's data: a tree over the last commit of branch
// (or, for a new branch, of start), a commit on it, and the branch moved, or created,
// to it. The branch moves only forward, so GitHub rejects the commit if someone pushed
// to it in between.
func (h host) Commit(ctx context.Context, branch, start string, changes []lifecycle.Change) (lifecycle.Commit, error) {
	owner, name := h.r.state.owner, h.r.state.name
	from := branch
	if start != "" {
		from = start
	}
	parent, err := h.head(ctx, from)
	if err != nil {
		return lifecycle.Commit{}, err
	}
	entries := make([]*gh.TreeEntry, 0, len(changes))
	for _, c := range changes {
		entries = append(entries, &gh.TreeEntry{Path: new(c.Path), Mode: new("100644"), Type: new("blob"), Content: new(c.Content)})
	}
	tree, _, err := h.r.client.Git.CreateTree(ctx, owner, name, parent.GetTree().GetSHA(), entries)
	if err != nil {
		return lifecycle.Commit{}, fmt.Errorf("github: tree on %q: %w", from, err)
	}
	commit := gh.Commit{Message: new(lifecycle.CommitMessage), Tree: tree, Parents: []*gh.Commit{{SHA: parent.SHA}}}
	c, _, err := h.r.client.Git.CreateCommit(ctx, owner, name, commit, nil)
	if err != nil {
		return lifecycle.Commit{}, fmt.Errorf("github: commit to %q: %w", branch, err)
	}
	if err := h.moveBranch(ctx, branch, start != "", c.GetSHA()); err != nil {
		return lifecycle.Commit{}, err
	}
	return lifecycle.Commit{SHA: c.GetSHA(), At: c.GetCommitter().GetDate().Time}, nil
}

// head returns the last commit of branch.
func (h host) head(ctx context.Context, branch string) (*gh.Commit, error) {
	ref, _, err := h.r.client.Git.GetRef(ctx, h.r.state.owner, h.r.state.name, "heads/"+branch)
	if err != nil {
		return nil, fmt.Errorf("github: branch %q: %w", branch, err)
	}
	c, _, err := h.r.client.Git.GetCommit(ctx, h.r.state.owner, h.r.state.name, ref.GetObject().GetSHA())
	if err != nil {
		return nil, fmt.Errorf("github: last commit of %q: %w", branch, err)
	}
	return c, nil
}

// moveBranch points branch at sha: a new branch is created there, an existing one
// moves.
func (h host) moveBranch(ctx context.Context, branch string, isNew bool, sha string) error {
	owner, name := h.r.state.owner, h.r.state.name
	if isNew {
		if _, _, err := h.r.client.Git.CreateRef(ctx, owner, name, gh.CreateRef{Ref: "refs/heads/" + branch, SHA: sha}); err != nil {
			return fmt.Errorf("github: create branch %q: %w", branch, err)
		}
		h.r.state.undo.Push(h.deleteBranch(owner, name, branch))
		return nil
	}
	if _, _, err := h.r.client.Git.UpdateRef(ctx, owner, name, "heads/"+branch, gh.UpdateRef{SHA: sha}); err != nil {
		return fmt.Errorf("github: push to %q: %w", branch, err)
	}
	// A commit on an existing branch has no undo: its history is never rewritten.
	return nil
}

// deleteBranch is the undo of creating branch in owner/name.
func (h host) deleteBranch(owner, name, branch string) func(context.Context) error {
	return func(ctx context.Context) error {
		if _, err := h.r.client.Git.DeleteRef(ctx, owner, name, "heads/"+branch); err != nil {
			return fmt.Errorf("github: delete branch %q: %w", branch, err)
		}
		return nil
	}
}

// toMergeRequest returns the worktree's view of pr.
func toMergeRequest(pr *gh.PullRequest) lifecycle.MergeRequest {
	return lifecycle.MergeRequest{
		ID:           int64(pr.GetNumber()),
		URL:          pr.GetHTMLURL(),
		SourceBranch: pr.GetHead().GetRef(),
		Open:         pr.GetState() == "open",
		State:        pr.GetState(),
		SHA:          pr.GetHead().GetSHA(),
		At:           pr.GetCreatedAt().Time,
	}
}
