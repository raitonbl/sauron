package lifecycle

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"time"

	"github.com/raitonbl/sauron/plugin-sdk/step"

	"github.com/raitonbl/sauron/cli/internal/execution/integration/service"
)

var (
	// A new branch needs a change to differ from its base.
	errNoChanges                = errors.New("no file change is staged")
	errSecondCommit             = errors.New("the scenario has already made its commit")
	errMergeRequestAlreadyNamed = errors.New("the context already names a merge request")
	errMergeRequestNotOpen      = errors.New("the merge request is not open")
	errNoBranch                 = errors.New("no branch: the context names neither a branch nor a merge request")
	errBranchNamed              = errors.New("the context already names the branch")
	errBranchMissing            = errors.New("the branch does not exist")
	errBranchExists             = errors.New("the new branch already exists")
	ErrBranchNotCreated         = errors.New("the new branch is not created yet: a commit or a merge request creates it")
	ErrNotAFile                 = errors.New("not a file")
	// A WorktreeHost's Read wraps it when the host answers that the file does not exist,
	// and for no other failure.
	ErrFileNotFound = errors.New("file not found")
)

func MergeRequestTitle(source, target string) string {
	return "Sauron: " + source + " into " + target
}

// The errors of a WorktreeHost carry the provider's prefix.
type WorktreeHost interface {
	RequireProject() error
	BranchExists(ctx context.Context, name string) (bool, error)
	MergeRequest(ctx context.Context, id int64) (MergeRequest, error)
	OpenMergeRequest(ctx context.Context, source, target string) (MergeRequest, error)
	Read(ctx context.Context, path, ref string) (File, error)
	// When start is not empty, branch is new: the host creates it from start with the
	// commit.
	Commit(ctx context.Context, branch, start, message string, changes []Change) (Commit, error)
}

// For a host whose commit must know whether each staged file exists and in which version,
// such as GitLab's create and update actions guarded by the file's last commit.
type worktreeStater interface {
	Stat(ctx context.Context, path, ref string) (File, error)
}

type File struct {
	Exists bool
	// Empty for Stat.
	Content string
	// For a host that guards its commits, such as GitLab's last commit ID; empty otherwise.
	Version string
}

type Change struct {
	Path    string
	Content string
	// The file as it was when first staged: a later change to the file keeps them.
	Exists  bool
	Version string
}

type MergeRequest struct {
	// What the language names it by: GitLab's IID, GitHub's number.
	ID           int64
	URL          string
	SourceBranch string
	Open         bool
	State        string
	// Read only after OpenMergeRequest; OpenedAt is by the host's clock.
	HeadSHA  string
	OpenedAt time.Time
}

type Commit struct {
	SHA string
	// The commit's page on the host.
	URL string
	// By the host's clock.
	At time.Time
}

// It holds one scenario's state: every scenario gets a new value.
type Worktree struct {
	host   WorktreeHost
	state  service.RepositoryState
	prefix string
	branch *branch
	// The one the context named or the scenario opened.
	mergeRequest *MergeRequest
	changes      []Change
	committed    bool
}

func (mr MergeRequest) ref() step.MergeRequest {
	return step.MergeRequest{ID: mr.ID, URL: mr.URL}
}

func NewWorktree(prefix string, host WorktreeHost, state service.RepositoryState) *Worktree {
	return &Worktree{prefix: prefix, host: host, state: state}
}

type branch struct {
	name string
	// The branch a new branch is created from; empty once the branch exists.
	base                 string
	isMergeRequestSource bool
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

// An engine cannot start on a branch that is still to be created.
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

func (w *Worktree) MergeRequestIsOpen(ctx context.Context, id int) (context.Context, error) {
	if err := w.host.RequireProject(); err != nil {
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

func (w *Worktree) Branch(ctx context.Context, name string) (context.Context, error) {
	if err := w.requireNoBranchNamed(); err != nil {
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

// Until the branch is created, files are read from base and no Git ref is recorded: an
// engine cannot start on a branch that does not exist. Cleanup removes the branch.
func (w *Worktree) NewBranch(ctx context.Context, name, base string) (context.Context, error) {
	if err := w.requireNoBranchNamed(); err != nil {
		return ctx, err
	}
	w.branch = &branch{name: name, base: base}
	return ctx, nil
}

func (w *Worktree) NewBranchMatching(ctx context.Context, glob step.Glob, base string) (context.Context, error) {
	name, err := w.randomBranchName(glob)
	if err != nil {
		return ctx, fmt.Errorf("%s: %w", w.prefix, err)
	}
	return w.NewBranch(ctx, name, base)
}

// With no branch named, the commit goes to the source branch of the merge request and the event
// is a merge request event; otherwise a push.
func (w *Worktree) CommitIsPushed(ctx context.Context) (context.Context, error) {
	if err := w.host.RequireProject(); err != nil {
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
	if b.isMergeRequestSource {
		ref.MergeRequest, ref.Event = w.mergeRequest.ref(), step.EventMergeRequest
	}
	return ctx, w.record(ref)
}

// Staged changes are committed first: a new branch needs them to differ from its base.
// With none, on an existing branch, the merge request is opened on its last commit.
func (w *Worktree) MergeRequestIsOpenedInto(ctx context.Context, into string) (context.Context, error) {
	if err := w.requireNoMergeRequestNamed(); err != nil {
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
	return ctx, w.record(step.GitRef{Branch: b.name, SHA: mr.HeadSHA, MergeRequest: mr.ref(), Event: step.EventMergeRequest, At: mr.OpenedAt})
}

func (w *Worktree) workingBranch() (branch, error) {
	switch {
	case w.branch != nil:
		return *w.branch, nil
	case w.mergeRequest != nil:
		return branch{name: w.mergeRequest.SourceBranch, isMergeRequestSource: true}, nil
	default:
		return branch{}, w.fail(errNoBranch)
	}
}

func (w *Worktree) requireNoBranchNamed() error {
	if err := w.host.RequireProject(); err != nil {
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

func (w *Worktree) requireNoMergeRequestNamed() error {
	if err := w.host.RequireProject(); err != nil {
		return err
	}
	if w.mergeRequest != nil {
		return w.errorf(errMergeRequestAlreadyNamed, "%d", w.mergeRequest.ID)
	}
	return nil
}

// A new branch must not exist yet, or cleanup would delete a branch the scenario did not
// create.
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
	c, err := w.host.Commit(ctx, b.name, b.base, w.state.CommitMessage(), slices.Clone(w.changes))
	if err != nil {
		return Commit{}, err
	}
	if err := w.state.SetCommit(c.SHA, c.URL); err != nil {
		return Commit{}, fmt.Errorf("%s: record the commit: %w", w.prefix, err)
	}
	w.changes, w.committed = nil, true
	if b.isNew() {
		w.branch.base = ""
	}
	return c, nil
}

func (w *Worktree) record(ref step.GitRef) error {
	if err := w.state.SetGitRef(ref); err != nil {
		return fmt.Errorf("%s: record the Git ref: %w", w.prefix, err)
	}
	return nil
}
