// Package worktree implements the repository sentences of the language for any Git
// host: the branch a scenario works on, its merge request, the changes it stages and
// the one commit it makes, and the Git ref of what it did, recorded in the scenario's
// State. A provider implements Host, the calls only it knows how to make;
// Worktree holds the rules, so providers differ only in their API.
package worktree

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"time"

	"github.com/delfimarime/hecate/cli/internal/integration/provider"
	"github.com/delfimarime/hecate/plugin-sdk/step"
)

var (
	// errNoChanges is returned by a committing action with nothing staged: a commit
	// must contain at least one file change, and a new branch needs one to differ
	// from its base.
	errNoChanges = errors.New("no file change is staged")
	// errSecondCommit is returned by a second committing action: a scenario makes at
	// most one commit.
	errSecondCommit = errors.New("the scenario has already made its commit")
	// errMergeRequestExists is returned when the scenario opens a merge request while
	// the context already names one.
	errMergeRequestExists = errors.New("the context already names a merge request")
	// errMergeRequestNotOpen is returned when the merge request the context names is
	// not open.
	errMergeRequestNotOpen = errors.New("the merge request is not open")
	// ErrNoBranch is returned by an action that needs the branch the scenario works on
	// when the context names neither a branch nor a merge request.
	ErrNoBranch = errors.New("no branch: the context names neither a branch nor a merge request")
	// errBranchNamed is returned when the context names the branch a second time.
	errBranchNamed = errors.New("the context already names the branch")
	// errBranchMissing is returned when the branch the context names does not exist.
	errBranchMissing = errors.New("the branch does not exist")
	// errBranchExists is returned when a new branch already exists.
	errBranchExists = errors.New("the new branch already exists")
	// ErrBranchNotCreated is returned when a workflow is started on a new branch that no
	// commit or merge request has created yet.
	ErrBranchNotCreated = errors.New("the new branch is not created yet: a commit or a merge request creates it")
	// errUnknownEcosystem is returned when a staging sentence names an ecosystem no
	// editor sets.
	errUnknownEcosystem = errors.New("unknown ecosystem")
	// ErrNotAFile is returned by a Host's Read when path is not a file, such as a
	// directory.
	ErrNotAFile = errors.New("not a file")
)

// CommitMessage is the message of the commit a scenario makes.
const CommitMessage = "test: change made by a Hecate scenario"

// MergeRequestTitle returns the title of the merge request a scenario opens from source
// into target.
func MergeRequestTitle(source, target string) string {
	return "Hecate: " + source + " into " + target
}

// Host is what a provider does on its Git host, for Worktree. Its errors carry the
// provider's prefix.
type Host interface {
	// Require fails when the scenario has not named the project yet.
	Require() error
	// BranchExists reports whether the branch name exists.
	BranchExists(ctx context.Context, name string) (bool, error)
	// MergeRequest reads the merge request id.
	MergeRequest(ctx context.Context, id int64) (MergeRequest, error)
	// OpenMergeRequest opens a merge request from source into target.
	OpenMergeRequest(ctx context.Context, source, target string) (MergeRequest, error)
	// Read reads the file at path on ref, with its content.
	Read(ctx context.Context, path, ref string) (File, error)
	// Commit makes one commit of changes on branch. When start is not empty, branch is
	// new: the host creates it from start with the commit.
	Commit(ctx context.Context, branch, start string, changes []Change) (Commit, error)
}

// Stater is a Host whose commit needs to know, for each staged file, whether it
// exists and in which version, such as GitLab's create and update actions guarded by
// the file's last commit. Worktree asks it when a file is staged whole.
type Stater interface {
	// Stat reads whether the file at path exists on ref, and its version, without its
	// content.
	Stat(ctx context.Context, path, ref string) (File, error)
}

// File is a file on a branch, as a host reads it.
type File struct {
	// Exists reports whether the file exists.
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

// MergeRequest is a merge request (a pull request on GitHub), as a host reads it.
type MergeRequest struct {
	// ID is what the language names it by: GitLab's IID, GitHub's number.
	ID int64
	// URL is its web page.
	URL string
	// SourceBranch is the branch it merges from.
	SourceBranch string
	// Open reports whether it is open; State is the host's word for its state.
	Open  bool
	State string
	// SHA is its head commit, and At when it was opened, by the host's clock; read on
	// an opening.
	SHA string
	At  time.Time
}

// Commit is the commit a host made.
type Commit struct {
	SHA string
	// At is when the host made it, by its clock.
	At time.Time
}

// Config is how a provider's Worktree reports errors.
type Config struct {
	// Prefix names the provider in errors.
	Prefix string
}

// Worktree implements the repository sentences of provider.Repository but Project,
// which reads the provider's own project. A provider's Repository embeds it. It
// holds one scenario's state, so a scenario gets a new value.
type Worktree struct {
	host   Host
	shared provider.RepositoryState
	cfg    Config
	// branch is the branch the context named; nil when it named none.
	branch *branch
	// mergeRequest is "the merge request": the one the context named or the scenario
	// opened. Nil until one of them runs.
	mergeRequest *MergeRequest
	changes      []Change
	// committed is set once the scenario made its commit: it makes at most one.
	committed bool
}

func (mr MergeRequest) ref() step.MergeRequest {
	return step.MergeRequest{ID: mr.ID, URL: mr.URL}
}

// New returns the Worktree of one scenario on host, recording Git refs in shared.
func New(host Host, shared provider.RepositoryState, cfg Config) *Worktree {
	return &Worktree{host: host, shared: shared, cfg: cfg}
}

// branch is the branch a scenario works on.
type branch struct {
	name string
	// base is the branch a new branch is created from; empty once the branch exists.
	base string
	// mergeRequest is set when the branch is the source branch of the merge request.
	mergeRequest bool
}

// isNew reports whether the branch is still to be created.
func (b branch) isNew() bool {
	return b.base != ""
}

// readRef is where the branch's files are read from: its base while it is new.
func (b branch) readRef() string {
	if b.isNew() {
		return b.base
	}
	return b.name
}

// RequireBranchCreated fails with ErrBranchNotCreated while the new branch the
// context named is still to be created: an engine cannot start on it.
func (w *Worktree) RequireBranchCreated() error {
	if w.branch != nil && w.branch.isNew() {
		return w.errorf(ErrBranchNotCreated, "%q", w.branch.name)
	}
	return nil
}

// errorf returns sentinel with the provider's prefix and what format says.
func (w *Worktree) errorf(sentinel error, format string, args ...any) error {
	return fmt.Errorf("%s: %w: %s", w.cfg.Prefix, sentinel, fmt.Sprintf(format, args...))
}

// fail returns sentinel with the provider's prefix.
func (w *Worktree) fail(sentinel error) error {
	return fmt.Errorf("%s: %w", w.cfg.Prefix, sentinel)
}

// MergeRequestIsOpen implements `And the merge request {{.id}} is open`: the scenario
// works on an existing merge request, and fails if it is not open. With no branch
// named, its source branch is the branch the scenario works on.
func (w *Worktree) MergeRequestIsOpen(ctx context.Context, id int) (context.Context, error) {
	if err := w.host.Require(); err != nil {
		return ctx, err //nolint:wrapcheck // the host's own error, already prefixed
	}
	mr, err := w.host.MergeRequest(ctx, int64(id))
	if err != nil {
		return ctx, err //nolint:wrapcheck // the host's own error, already prefixed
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

// Branch implements `And the branch {{.branch}}`: the scenario works on an existing
// branch, in place. Commits stay in its history; it is never deleted.
func (w *Worktree) Branch(ctx context.Context, name string) (context.Context, error) {
	if err := w.beforeBranch(); err != nil {
		return ctx, err
	}
	exists, err := w.host.BranchExists(ctx, name)
	if err != nil {
		return ctx, err //nolint:wrapcheck // the host's own error, already prefixed
	}
	if !exists {
		return ctx, w.errorf(errBranchMissing, "%q", name)
	}
	w.branch = &branch{name: name}
	return ctx, w.record(step.GitRef{Branch: name})
}

// NewBranch implements `And a new branch {{.name}} based on {{.base}}`. The branch is
// created lazily, by the commit or merge request that needs it, and removed by
// cleanup. Files are read from base until then, and no Git ref is recorded: an engine
// cannot start on a branch that does not exist.
func (w *Worktree) NewBranch(ctx context.Context, name, base string) (context.Context, error) {
	if err := w.beforeBranch(); err != nil {
		return ctx, err
	}
	w.branch = &branch{name: name, base: base}
	return ctx, nil
}

// NewBranchMatching implements `And a new branch matching {{.pattern}} based on
// {{.base}}`: a new branch named from the glob.
func (w *Worktree) NewBranchMatching(ctx context.Context, glob step.Glob, base string) (context.Context, error) {
	name, err := branchName(glob)
	if err != nil {
		return ctx, fmt.Errorf("%s: %w", w.cfg.Prefix, err)
	}
	return w.NewBranch(ctx, name, base)
}

// CommitIsPushed implements `When a commit is pushed`: the staged changes go to the
// branch the scenario works on. With no branch named, that is the source branch of
// the merge request, and the event is a merge request event; otherwise a push.
func (w *Worktree) CommitIsPushed(ctx context.Context) (context.Context, error) {
	if err := w.host.Require(); err != nil {
		return ctx, err //nolint:wrapcheck // the host's own error, already prefixed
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

// MergeRequestIsOpenedInto implements `When a merge request is opened into
// {{.target}}`, from the branch the scenario works on. Staged changes are committed
// first; a new branch needs them, since it would not differ from its base. With none,
// on an existing branch, the merge request is opened in place on its last commit.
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
		return ctx, err //nolint:wrapcheck // the host's own error, already prefixed
	}
	w.mergeRequest = &mr
	return ctx, w.record(step.GitRef{Branch: b.name, SHA: mr.SHA, MergeRequest: mr.ref(), Event: step.EventMergeRequest, At: mr.At})
}

// workingBranch returns the branch the scenario works on: the one the context named,
// or the source branch of the merge request.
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

// beforeBranch checks the context can name a branch: once, and not besides a merge
// request, whose source branch is the branch.
func (w *Worktree) beforeBranch() error {
	if err := w.host.Require(); err != nil {
		return err //nolint:wrapcheck // the host's own error, already prefixed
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

// beforeOpening checks a merge request can be opened.
func (w *Worktree) beforeOpening() error {
	if err := w.host.Require(); err != nil {
		return err //nolint:wrapcheck // the host's own error, already prefixed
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
			return Commit{}, err //nolint:wrapcheck // the host's own error, already prefixed
		}
		if exists {
			return Commit{}, w.errorf(errBranchExists, "%q", b.name)
		}
	}
	c, err := w.host.Commit(ctx, b.name, b.base, slices.Clone(w.changes))
	if err != nil {
		return Commit{}, err //nolint:wrapcheck // the host's own error, already prefixed
	}
	w.changes, w.committed = nil, true
	if b.isNew() {
		w.branch.base = ""
	}
	return c, nil
}

// record writes what the repository worked on to the scenario's shared state.
func (w *Worktree) record(ref step.GitRef) error {
	if err := w.shared.WithGitRef(ref); err != nil {
		return fmt.Errorf("%s: record the Git ref: %w", w.cfg.Prefix, err)
	}
	return nil
}
