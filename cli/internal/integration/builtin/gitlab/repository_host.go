package gitlab

import (
	"context"
	"encoding/base64"
	"errors"
	"fmt"
	"time"

	gl "gitlab.com/gitlab-org/api/client-go"

	"github.com/delfimarime/sauron/cli/internal/integration/service/lifecycle"
)

// host carries out the repository sentences' calls on GitLab, for the worktree. It is
// also a lifecycle.WorktreeStater: each staged file is created or updated, an update guarded by
// the commit the file was last changed in, so GitLab rejects the commit if someone
// changes the file in between.
type host struct {
	r *Repository
}

func (h host) Require() error {
	_, err := h.r.state.requireProject()
	return err
}

func (h host) BranchExists(ctx context.Context, name string) (bool, error) {
	_, _, err := h.r.client.Branches.GetBranch(h.r.state.project.ID, name, gl.WithContext(ctx))
	switch {
	case err == nil:
		return true, nil
	case errors.Is(err, gl.ErrNotFound):
		return false, nil
	default:
		return false, fmt.Errorf("gitlab: branch %q: %w", name, err)
	}
}

func (h host) MergeRequest(ctx context.Context, id int64) (lifecycle.MergeRequest, error) {
	mr, _, err := h.r.client.MergeRequests.GetMergeRequest(h.r.state.project.ID, id, nil, gl.WithContext(ctx))
	if err != nil {
		return lifecycle.MergeRequest{}, fmt.Errorf("gitlab: merge request !%d: %w", id, err)
	}
	return toMergeRequest(mr), nil
}

func (h host) OpenMergeRequest(ctx context.Context, source, target string) (lifecycle.MergeRequest, error) {
	opts := &gl.CreateMergeRequestOptions{
		Title:        new(lifecycle.MergeRequestTitle(source, target)),
		SourceBranch: new(source),
		TargetBranch: new(target),
	}
	mr, _, err := h.r.client.MergeRequests.CreateMergeRequest(h.r.state.project.ID, opts, gl.WithContext(ctx))
	if err != nil {
		return lifecycle.MergeRequest{}, fmt.Errorf("gitlab: merge request from %q into %q: %w", source, target, err)
	}
	h.r.state.undo.PushMergeRequest(h.closeMergeRequest(h.r.state.project.ID, mr.IID))
	return toMergeRequest(mr), nil
}

// closeMergeRequest is the undo of opening merge request iid.
func (h host) closeMergeRequest(project, iid int64) func(context.Context) error {
	return func(ctx context.Context) error {
		opts := &gl.UpdateMergeRequestOptions{StateEvent: new("close")}
		if _, _, err := h.r.client.MergeRequests.UpdateMergeRequest(project, iid, opts, gl.WithContext(ctx)); err != nil {
			return fmt.Errorf("gitlab: close merge request !%d: %w", iid, err)
		}
		return nil
	}
}

func (h host) Read(ctx context.Context, path, ref string) (lifecycle.File, error) {
	f, _, err := h.r.client.RepositoryFiles.GetFile(h.r.state.project.ID, path, &gl.GetFileOptions{Ref: new(ref)}, gl.WithContext(ctx))
	if errors.Is(err, gl.ErrNotFound) {
		return lifecycle.File{}, fmt.Errorf("file %q on %q: %w", path, ref, lifecycle.ErrFileNotFound)
	}
	if err != nil {
		return lifecycle.File{}, fmt.Errorf("file %q on %q: %w", path, ref, err)
	}
	content := []byte(f.Content)
	if f.Encoding == "base64" {
		if content, err = base64.StdEncoding.DecodeString(f.Content); err != nil {
			return lifecycle.File{}, fmt.Errorf("file %q on %q: %w", path, ref, err)
		}
	}
	return lifecycle.File{Exists: true, Content: string(content), Version: f.LastCommitID}, nil
}

func (h host) Stat(ctx context.Context, path, ref string) (lifecycle.File, error) {
	f, _, err := h.r.client.RepositoryFiles.GetFileMetaData(h.r.state.project.ID, path, &gl.GetFileMetaDataOptions{Ref: new(ref)}, gl.WithContext(ctx))
	switch {
	case errors.Is(err, gl.ErrNotFound):
		return lifecycle.File{}, nil
	case err != nil:
		return lifecycle.File{}, fmt.Errorf("gitlab: file %q on %q: %w", path, ref, err)
	default:
		return lifecycle.File{Exists: true, Version: f.LastCommitID}, nil
	}
}

func (h host) Commit(ctx context.Context, branch, start string, changes []lifecycle.Change) (lifecycle.Commit, error) {
	project := h.r.state.project.ID
	opts := &gl.CreateCommitOptions{Branch: new(branch), CommitMessage: new(lifecycle.CommitMessage), Actions: toActions(changes)}
	if start != "" {
		opts.StartBranch = new(start)
	}
	c, _, err := h.r.client.Commits.CreateCommit(project, opts, gl.WithContext(ctx))
	if err != nil {
		return lifecycle.Commit{}, fmt.Errorf("gitlab: commit to %q: %w", branch, err)
	}
	// A commit on an existing branch has no undo: its history is never rewritten.
	if start != "" {
		h.r.state.undo.Push(h.deleteBranch(project, branch))
	}
	return lifecycle.Commit{SHA: c.ID, At: timeOf(c.CreatedAt)}, nil
}

// deleteBranch is the undo of creating branch.
func (h host) deleteBranch(project int64, branch string) func(context.Context) error {
	return func(ctx context.Context) error {
		if _, err := h.r.client.Branches.DeleteBranch(project, branch, gl.WithContext(ctx)); err != nil {
			return fmt.Errorf("gitlab: delete branch %q: %w", branch, err)
		}
		return nil
	}
}

// toActions returns the commit actions of changes: an update of a file that existed
// when staged, guarded by its last commit, or the creation of one that did not.
func toActions(changes []lifecycle.Change) []*gl.CommitActionOptions {
	actions := make([]*gl.CommitActionOptions, 0, len(changes))
	for _, c := range changes {
		a := &gl.CommitActionOptions{Action: gl.Ptr(gl.FileCreate), FilePath: new(c.Path), Content: new(c.Content)}
		if c.Exists {
			a.Action = gl.Ptr(gl.FileUpdate)
			if c.Version != "" {
				a.LastCommitID = new(c.Version)
			}
		}
		actions = append(actions, a)
	}
	return actions
}

// toMergeRequest returns the worktree's view of mr.
func toMergeRequest(mr *gl.MergeRequest) lifecycle.MergeRequest {
	return lifecycle.MergeRequest{
		ID:           mr.IID,
		URL:          mr.WebURL,
		SourceBranch: mr.SourceBranch,
		Open:         mr.State == "opened",
		State:        mr.State,
		SHA:          mr.SHA,
		At:           timeOf(mr.CreatedAt),
	}
}

// timeOf returns t, or the zero time when GitLab did not report it.
func timeOf(t *time.Time) time.Time {
	if t == nil {
		return time.Time{}
	}
	return *t
}
