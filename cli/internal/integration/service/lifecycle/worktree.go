package lifecycle

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"time"

	"github.com/delfimarime/sauron/cli/internal/integration/service"
	"github.com/delfimarime/sauron/plugin-sdk/step"
)

var (
	// A new branch needs a change to differ from its base.
	errNoChanges           = errors.New("no file change is staged")
	errSecondCommit        = errors.New("the scenario has already made its commit")
	errMergeRequestExists  = errors.New("the context already names a merge request")
	errMergeRequestNotOpen = errors.New("the merge request is not open")
	ErrNoBranch            = errors.New("no branch: the context names neither a branch nor a merge request")
	errBranchNamed         = errors.New("the context already names the branch")
	errBranchMissing       = errors.New("the branch does not exist")
	errBranchExists        = errors.New("the new branch already exists")
	ErrBranchNotCreated    = errors.New("the new branch is not created yet: a commit or a merge request creates it")
	ErrNotAFile            = errors.New("not a file")
	// ErrFileNotFound is wrapped by a WorktreeHost's Read when the host answers that the
	// file does not exist, and by no other failure.
	ErrFileNotFound = errors.New("file not found")
)

const CommitMessage = "test: change made by a Sauron scenario"

func MergeRequestTitle(source, target string) string {
	return "Sauron: " + source + " into " + target
}

// The errors of a WorktreeHost carry the provider's prefix.
type WorktreeHost interface {
	Require() error
	BranchExists(ctx context.Context, name string) (bool, error)
	MergeRequest(ctx context.Context, id int64) (MergeRequest, error)
	OpenMergeRequest(ctx context.Context, source, target string) (MergeRequest, error)
	Read(ctx context.Context, path, ref string) (File, error)
	// Commit makes one commit of changes on branch. When start is not empty, branch is
	// new: the host creates it from start with the commit.
	Commit(ctx context.Context, branch, start string, changes []Change) (Commit, error)
}

// WorktreeStater is a WorktreeHost whose commit needs to know, for each staged file, whether it
// exists and in which version, such as GitLab's create and update actions guarded by
// the file's last commit. Worktree asks it when a file is staged whole.
type WorktreeStater interface {
	// Stat reads whether the file at path exists on ref, and its version, without its
	// content.
	Stat(ctx context.Context, path, ref string) (File, error)
}

type File struct {
	Exists bool
	// Content is the file's content; empty for Stat.
	Content string
	// Version identifies the file's version for a host that guards its commits, such
	// as GitLab's last commit ID; empty otherwise.
	Version string
}

// Change is a file the commit writes, with its whole content, and the file as it
// was when staged.
type Change struct {
	Path    string
	Content string
	// Exists and Version are the file as staged against: whether it existed and its
	// version. They stay those of the first change to the file.
	Exists  bool
	Version string
}

type MergeRequest struct {
	// ID is what the language names it by: GitLab's IID, GitHub's number.
	ID           int64
	URL          string
	SourceBranch string
	Open         bool
	State        string
	// SHA is its head commit, and At when it was opened, by the host's clock; read on
	// an opening.
	SHA string
	At  time.Time
}

type Commit struct {
	SHA string
	// At is when the host made it, by its clock.
	At time.Time
}

// A provider's Repository embeds Worktree, which holds one scenario's state, so a scenario
// gets a new value.
type Worktree struct {
	host   WorktreeHost
	shared service.RepositoryState
	prefix string
	branch *branch
	// mergeRequest is "the merge request": the one the context named or the scenario
	// opened. Nil until one of them runs.
	mergeRequest *MergeRequest
	changes      []Change
	committed    bool
}

func (mr MergeRequest) ref() step.MergeRequest {
	return step.MergeRequest{ID: mr.ID, URL: mr.URL}
}

func NewWorktree(prefix string, host WorktreeHost, shared service.RepositoryState) *Worktree {
	return &Worktree{prefix: prefix, host: host, shared: shared}
}

type branch struct {
	name string
	// base is the branch a new branch is created from; empty once the branch exists.
	base         string
	mergeRequest bool
}

func (b branch) isNew() bool {
	return b.base != ""
}

func (b branch) readRef() string {
	if b.isNew() {
		return b.base
	}
	return b.name
}

// RequireBranchCreated fails with ErrBranchNotCreated while the new branch is still to be
// created: an engine cannot start on it.
func (w *Worktree) RequireBranchCreated() error {
	if w.branch != nil && w.branch.isNew() {
		return w.errorf(ErrBranchNotCreated, "%q", w.branch.name)
	}
	return nil
}

func (w *Worktree) errorf(sentinel error, format string, args ...any) error {
	return fmt.Errorf("%s: %w: %s", w.prefix, sentinel, fmt.Sprintf(format, args...))
}

func (w *Worktree) fail(sentinel error) error {
	return fmt.Errorf("%s: %w", w.prefix, sentinel)
}

// Fails if the merge request is not open. With no branch named, its source branch is the branch the scenario works on.
func (w *Worktree) MergeRequestIsOpen(ctx context.Context, id int) (context.Context, error) {
	if err := w.host.Require(); err != nil {
		return ctx, err
	}
	mr, err := w.host.MergeRequest(ctx, int64(id))
	if err != nil {
		return ctx, err
	}
	if !mr.Open {
		return ctx, w.errorf(errMergeRequestNotOpen, "%d is %s", id, mr.State)
	}
	if w.branch != nil {
		return ctx, w.errorf(errBranchNamed, "%q, so the merge request's source branch cannot be", w.branch.name)
	}
	w.mergeRequest = &mr
	return ctx, w.record(step.GitRef{Branch: mr.SourceBranch, MergeRequest: mr.ref()})
}

// The branch is used in place; commits stay in its history and it is never deleted.
func (w *Worktree) Branch(ctx context.Context, name string) (context.Context, error) {
	if err := w.beforeBranch(); err != nil {
		return ctx, err
	}
	exists, err := w.host.BranchExists(ctx, name)
	if err != nil {
		return ctx, err
	}
	if !exists {
		return ctx, w.errorf(errBranchMissing, "%q", name)
	}
	w.branch = &branch{name: name}
	return ctx, w.record(step.GitRef{Branch: name})
}

// The branch is created lazily, by the commit or merge request that needs it, and removed by
// cleanup. Files are read from base until then, and no Git ref is recorded: an engine
// cannot start on a branch that does not exist.
func (w *Worktree) NewBranch(ctx context.Context, name, base string) (context.Context, error) {
	if err := w.beforeBranch(); err != nil {
		return ctx, err
	}
	w.branch = &branch{name: name, base: base}
	return ctx, nil
}

func (w *Worktree) NewBranchMatching(ctx context.Context, glob step.Glob, base string) (context.Context, error) {
	name, err := branchName(glob)
	if err != nil {
		return ctx, fmt.Errorf("%s: %w", w.prefix, err)
	}
	return w.NewBranch(ctx, name, base)
}

// With no branch named, the commit goes to the source branch of the merge request and the event
// is a merge request event; otherwise a push.
func (w *Worktree) CommitIsPushed(ctx context.Context) (context.Context, error) {
	if err := w.host.Require(); err != nil {
		return ctx, err
	}
	b, err := w.workingBranch()
	if err != nil {
		return ctx, err
	}
	c, err := w.commitTo(ctx, b)
	if err != nil {
		return ctx, err
	}
	ref := step.GitRef{Branch: b.name, SHA: c.SHA, Event: step.EventPush, At: c.At}
	if b.mergeRequest {
		ref.MergeRequest, ref.Event = w.mergeRequest.ref(), step.EventMergeRequest
	}
	return ctx, w.record(ref)
}

// Staged changes are committed first; a new branch needs them, since it would not differ
// from its base. With none, on an existing branch, the merge request is opened in place on its
// last commit.
func (w *Worktree) MergeRequestIsOpenedInto(ctx context.Context, into string) (context.Context, error) {
	if err := w.beforeOpening(); err != nil {
		return ctx, err
	}
	b, err := w.workingBranch()
	if err != nil {
		return ctx, err
	}
	if b.isNew() || len(w.changes) > 0 {
		if _, err := w.commitTo(ctx, b); err != nil {
			return ctx, err
		}
	}
	mr, err := w.host.OpenMergeRequest(ctx, b.name, into)
	if err != nil {
		return ctx, err
	}
	w.mergeRequest = &mr
	return ctx, w.record(step.GitRef{Branch: b.name, SHA: mr.SHA, MergeRequest: mr.ref(), Event: step.EventMergeRequest, At: mr.At})
}

func (w *Worktree) workingBranch() (branch, error) {
	switch {
	case w.branch != nil:
		return *w.branch, nil
	case w.mergeRequest != nil:
		return branch{name: w.mergeRequest.SourceBranch, mergeRequest: true}, nil
	default:
		return branch{}, w.fail(ErrNoBranch)
	}
}

func (w *Worktree) beforeBranch() error {
	if err := w.host.Require(); err != nil {
		return err
	}
	switch {
	case w.branch != nil:
		return w.errorf(errBranchNamed, "%q", w.branch.name)
	case w.mergeRequest != nil:
		return w.errorf(errBranchNamed, "the source branch of merge request %d", w.mergeRequest.ID)
	default:
		return nil
	}
}

func (w *Worktree) beforeOpening() error {
	if err := w.host.Require(); err != nil {
		return err
	}
	if w.mergeRequest != nil {
		return w.errorf(errMergeRequestExists, "%d", w.mergeRequest.ID)
	}
	return nil
}

// commitTo makes the scenario's one commit with the staged changes on b, creating b
// first when it is new. A new branch must not exist yet, or cleanup would delete a
// branch the scenario did not create.
func (w *Worktree) commitTo(ctx context.Context, b branch) (Commit, error) {
	switch {
	case w.committed:
		return Commit{}, w.fail(errSecondCommit)
	case len(w.changes) == 0:
		return Commit{}, w.fail(errNoChanges)
	}
	if b.isNew() {
		exists, err := w.host.BranchExists(ctx, b.name)
		if err != nil {
			return Commit{}, err
		}
		if exists {
			return Commit{}, w.errorf(errBranchExists, "%q", b.name)
		}
	}
	c, err := w.host.Commit(ctx, b.name, b.base, slices.Clone(w.changes))
	if err != nil {
		return Commit{}, err
	}
	w.changes, w.committed = nil, true
	if b.isNew() {
		w.branch.base = ""
	}
	return c, nil
}

func (w *Worktree) record(ref step.GitRef) error {
	if err := w.shared.WithGitRef(ref); err != nil {
		return fmt.Errorf("%s: record the Git ref: %w", w.prefix, err)
	}
	return nil
}
