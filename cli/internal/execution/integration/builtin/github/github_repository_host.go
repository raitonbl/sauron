package github

import (
	"context"
	"fmt"

	gh "github.com/google/go-github/v93/github"

	"github.com/raitonbl/sauron/cli/internal/execution/integration/service/lifecycle"
)

// A pull request plays the merge request. Branches are read as Git refs, whose missing
// ones GitHub answers with a 404.
type worktreeHost struct {
	r *Repository
}

func (h worktreeHost) RequireProject() error {
	_, err := h.r.state.requireProject()
	return err
}

func (h worktreeHost) BranchExists(ctx context.Context, name string) (bool, error) {
	_, resp, err := h.r.client.Git.GetRef(ctx, h.r.state.owner, h.r.state.name, "heads/"+name)
	switch {
	case err == nil:
		return true, nil
	case isNotFound(resp, err):
		return false, nil
	default:
		return false, fmt.Errorf(providerName+": branch %q: %w", name, err)
	}
}

func (h worktreeHost) MergeRequest(ctx context.Context, id int64) (lifecycle.MergeRequest, error) {
	pr, _, err := h.r.client.PullRequests.Get(ctx, h.r.state.owner, h.r.state.name, int(id))
	if err != nil {
		return lifecycle.MergeRequest{}, fmt.Errorf(providerName+": pull request #%d: %w", id, err)
	}
	return h.toMergeRequest(pr), nil
}

func (h worktreeHost) OpenMergeRequest(ctx context.Context, source, target string) (lifecycle.MergeRequest, error) {
	body := gh.CreatePullRequest{Title: new(lifecycle.MergeRequestTitle(source, target)), Head: source, Base: target}
	pr, _, err := h.r.client.PullRequests.Create(ctx, h.r.state.owner, h.r.state.name, body)
	if err != nil {
		return lifecycle.MergeRequest{}, fmt.Errorf(providerName+": pull request from %q into %q: %w", source, target, err)
	}
	h.r.state.undo.PushMergeRequest(h.closePullRequest(h.r.state.owner, h.r.state.name, pr.GetNumber()))
	return h.toMergeRequest(pr), nil
}

func (h worktreeHost) closePullRequest(owner, name string, number int) func(context.Context) error {
	return func(ctx context.Context) error {
		if _, _, err := h.r.client.PullRequests.Edit(ctx, owner, name, number, &gh.PullRequest{State: new("closed")}); err != nil {
			return fmt.Errorf(providerName+": close pull request #%d: %w", number, err)
		}
		return nil
	}
}

func (h worktreeHost) Read(ctx context.Context, path, ref string) (lifecycle.File, error) {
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

// Made through Git's data: a tree over the last commit of branch (or of start, for a new branch), a
// commit on it, and the branch moved or created. The branch moves only forward, so GitHub rejects the
// commit if someone pushed in between.
func (h worktreeHost) Commit(ctx context.Context, branch, start, message string, changes []lifecycle.Change) (lifecycle.Commit, error) {
	owner, name := h.r.state.owner, h.r.state.name
	from := branch
	if start != "" {
		from = start
	}
	parent, err := h.headCommit(ctx, from)
	if err != nil {
		return lifecycle.Commit{}, err
	}
	entries := make([]*gh.TreeEntry, 0, len(changes))
	for _, c := range changes {
		entries = append(entries, &gh.TreeEntry{Path: new(c.Path), Mode: new("100644"), Type: new("blob"), Content: new(c.Content)})
	}
	tree, _, err := h.r.client.Git.CreateTree(ctx, owner, name, parent.GetTree().GetSHA(), entries)
	if err != nil {
		return lifecycle.Commit{}, fmt.Errorf(providerName+": tree on %q: %w", from, err)
	}
	commit := gh.Commit{Message: new(message), Tree: tree, Parents: []*gh.Commit{{SHA: parent.SHA}}}
	c, _, err := h.r.client.Git.CreateCommit(ctx, owner, name, commit, nil)
	if err != nil {
		return lifecycle.Commit{}, fmt.Errorf(providerName+": commit to %q: %w", branch, err)
	}
	if err := h.moveBranch(ctx, branch, start != "", c.GetSHA()); err != nil {
		return lifecycle.Commit{}, err
	}
	return lifecycle.Commit{SHA: c.GetSHA(), URL: c.GetHTMLURL(), At: c.GetCommitter().GetDate().Time}, nil
}

func (h worktreeHost) headCommit(ctx context.Context, branch string) (*gh.Commit, error) {
	ref, _, err := h.r.client.Git.GetRef(ctx, h.r.state.owner, h.r.state.name, "heads/"+branch)
	if err != nil {
		return nil, fmt.Errorf(providerName+": branch %q: %w", branch, err)
	}
	c, _, err := h.r.client.Git.GetCommit(ctx, h.r.state.owner, h.r.state.name, ref.GetObject().GetSHA())
	if err != nil {
		return nil, fmt.Errorf(providerName+": last commit of %q: %w", branch, err)
	}
	return c, nil
}

func (h worktreeHost) moveBranch(ctx context.Context, branch string, isNew bool, sha string) error {
	owner, name := h.r.state.owner, h.r.state.name
	if isNew {
		if _, _, err := h.r.client.Git.CreateRef(ctx, owner, name, gh.CreateRef{Ref: "refs/heads/" + branch, SHA: sha}); err != nil {
			return fmt.Errorf(providerName+": create branch %q: %w", branch, err)
		}
		h.r.state.undo.Push(h.deleteBranch(owner, name, branch))
		return nil
	}
	if _, _, err := h.r.client.Git.UpdateRef(ctx, owner, name, "heads/"+branch, gh.UpdateRef{SHA: sha}); err != nil {
		return fmt.Errorf(providerName+": push to %q: %w", branch, err)
	}
	// A commit on an existing branch has no undo: its history is never rewritten.
	return nil
}

func (h worktreeHost) deleteBranch(owner, name, branch string) func(context.Context) error {
	return func(ctx context.Context) error {
		if _, err := h.r.client.Git.DeleteRef(ctx, owner, name, "heads/"+branch); err != nil {
			return fmt.Errorf(providerName+": delete branch %q: %w", branch, err)
		}
		return nil
	}
}

func (h worktreeHost) toMergeRequest(pr *gh.PullRequest) lifecycle.MergeRequest {
	return lifecycle.MergeRequest{
		ID:           int64(pr.GetNumber()),
		URL:          pr.GetHTMLURL(),
		SourceBranch: pr.GetHead().GetRef(),
		Open:         pr.GetState() == "open",
		State:        pr.GetState(),
		HeadSHA:      pr.GetHead().GetSHA(),
		OpenedAt:     pr.GetCreatedAt().Time,
	}
}
