package gitlab

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/cucumber/godog"
	gl "gitlab.com/gitlab-org/api/client-go"

	"github.com/delfimarime/hecate/cli/pkg/sdk/workflow"
)

var (
	// ErrNoChanges is returned by a committing action with nothing staged: a commit
	// must contain at least one file change, and a new branch needs one to differ
	// from its base.
	ErrNoChanges = errors.New("gitlab: no file change is staged")
	// ErrSecondCommit is returned by a second committing action: a scenario makes at
	// most one commit.
	ErrSecondCommit = errors.New("gitlab: the scenario has already made its commit")
	// ErrNoMergeRequest is returned by a sentence about "the merge request" when the
	// context named none and the scenario opened none.
	ErrNoMergeRequest = errors.New("gitlab: no merge request: the context names none and the scenario opened none")
	// ErrMergeRequestExists is returned when the scenario opens a merge request while
	// the context already names one.
	ErrMergeRequestExists = errors.New("gitlab: the context already names a merge request")
	// ErrMergeRequestNotOpen is returned when the merge request the context names is
	// not open.
	ErrMergeRequestNotOpen = errors.New("gitlab: the merge request is not open")
	// ErrNoBranch is returned by an action that needs the branch the scenario works on
	// when the context names neither a branch nor a merge request.
	ErrNoBranch = errors.New("gitlab: no branch: the context names neither a branch nor a merge request")
	// ErrBranchNamed is returned when the context names the branch a second time.
	ErrBranchNamed = errors.New("gitlab: the context already names the branch")
	// ErrBranchExists is returned when a new branch already exists.
	ErrBranchExists = errors.New("gitlab: the new branch already exists")
	// ErrBranchNotCreated is returned when a workflow is started on a new branch that no
	// commit or merge request has created yet.
	ErrBranchNotCreated = errors.New("gitlab: the new branch is not created yet: a commit or a merge request creates it")
)

// commitMessage is the message of the commit a scenario makes.
const commitMessage = "test: change made by a Hecate scenario"

// errParameters is returned by a Git action given parameters: GitLab's API cannot
// pass variables with a commit or a merge request.
var errParameters = fmt.Errorf("%w: GitLab's API cannot pass parameters with a commit or a merge request", ErrUnsupported)

// MergeRequestIsOpen implements `And the merge request {{.id}} is open`: the scenario
// works on an existing merge request, and fails if it is not open. With no branch
// named, its source branch is the branch the scenario works on.
func (a *GitlabAPI) MergeRequestIsOpen(ctx context.Context, id int) (context.Context, error) {
	if a.state.project == nil {
		return ctx, ErrNoProject
	}
	mr, _, err := a.client.MergeRequests.GetMergeRequest(a.state.project.ID, int64(id), nil, gl.WithContext(ctx))
	if err != nil {
		return ctx, fmt.Errorf("gitlab: merge request !%d: %w", id, err)
	}
	if mr.State != "opened" {
		return ctx, fmt.Errorf("%w: !%d is %s", ErrMergeRequestNotOpen, id, mr.State)
	}
	if a.state.branch != nil {
		return ctx, fmt.Errorf("%w: %q, so the merge request's source branch cannot be", ErrBranchNamed, a.state.branch.name)
	}
	a.state.mergeRequest = mr
	return ctx, nil
}

// Branch implements `And the branch {{.branch}}`: the scenario works on an existing
// branch, in place. Commits stay in its history; it is never deleted.
func (a *GitlabAPI) Branch(ctx context.Context, branch string) (context.Context, error) {
	if err := a.beforeBranch(); err != nil {
		return ctx, err
	}
	if _, _, err := a.client.Branches.GetBranch(a.state.project.ID, branch, gl.WithContext(ctx)); err != nil {
		return ctx, fmt.Errorf("gitlab: branch %q: %w", branch, err)
	}
	a.state.branch = &workBranch{name: branch}
	return ctx, nil
}

// NewBranch implements `And a new branch {{.name}} based on {{.base}}`. The branch is
// created lazily, by the commit or merge request that needs it, and removed by
// cleanup. Files are read from base until then.
func (a *GitlabAPI) NewBranch(ctx context.Context, name, base string) (context.Context, error) {
	if err := a.beforeBranch(); err != nil {
		return ctx, err
	}
	a.state.branch = &workBranch{name: name, base: base}
	return ctx, nil
}

// NewBranchMatching implements `And a new branch matching {{.pattern}} based on
// {{.base}}`: a new branch named from the glob pattern.
func (a *GitlabAPI) NewBranchMatching(ctx context.Context, pattern, base string) (context.Context, error) {
	name, err := workflow.BranchMatching(pattern)
	if err != nil {
		return ctx, fmt.Errorf("gitlab: %w", err)
	}
	return a.NewBranch(ctx, name, base)
}

// CommitIsPushed implements `When a commit is pushed`: the staged changes go to the
// branch the scenario works on. With no branch named, that is the source branch of
// the merge request, and the expectations refer to the merge request's next
// pipeline; otherwise to the push pipeline of the commit.
func (a *GitlabAPI) CommitIsPushed(ctx context.Context, params *godog.Table) (context.Context, error) {
	if params != nil {
		return ctx, errParameters
	}
	if a.state.project == nil {
		return ctx, ErrNoProject
	}
	b, err := a.workingBranch()
	if err != nil {
		return ctx, err
	}
	c, err := a.commitTo(ctx, b)
	if err != nil {
		return ctx, err
	}
	if b.mergeRequest {
		a.expectWorkflow(trigger{mergeRequest: a.state.mergeRequest.IID, after: timeOf(c.CreatedAt)})
	} else {
		a.expectWorkflow(trigger{sha: c.ID})
	}
	return ctx, nil
}

// MergeRequestIsOpenedInto implements `When a merge request is opened into
// {{.target}}`, from the branch the scenario works on. Staged changes are committed
// first; a new branch needs them, since it would not differ from its base. With none,
// on an existing branch, the merge request is opened in place on its last commit.
func (a *GitlabAPI) MergeRequestIsOpenedInto(ctx context.Context, into string, params *godog.Table) (context.Context, error) {
	if err := a.beforeOpening(params); err != nil {
		return ctx, err
	}
	b, err := a.workingBranch()
	if err != nil {
		return ctx, err
	}
	if b.isNew() || len(a.state.Commits()) > 0 {
		if _, err := a.commitTo(ctx, b); err != nil {
			return ctx, err
		}
	}
	return ctx, a.openMergeRequest(ctx, b.name, into)
}

// workBranch is the branch a scenario works on.
type workBranch struct {
	name string
	// base is the branch a new branch is created from; empty once the branch exists.
	base string
	// mergeRequest is set when the branch is the source branch of the merge request.
	mergeRequest bool
}

// isNew reports whether the branch is still to be created.
func (b workBranch) isNew() bool {
	return b.base != ""
}

// readRef is where the branch's files are read from: its base while it is new.
func (b workBranch) readRef() string {
	if b.isNew() {
		return b.base
	}
	return b.name
}

// workingBranch returns the branch the scenario works on: the one the context named,
// or the source branch of the merge request.
func (a *GitlabAPI) workingBranch() (workBranch, error) {
	switch {
	case a.state.branch != nil:
		return *a.state.branch, nil
	case a.state.mergeRequest != nil:
		return workBranch{name: a.state.mergeRequest.SourceBranch, mergeRequest: true}, nil
	default:
		return workBranch{}, ErrNoBranch
	}
}

// beforeBranch checks the context can name a branch: once, and not besides a merge
// request, whose source branch is the branch.
func (a *GitlabAPI) beforeBranch() error {
	switch {
	case a.state.project == nil:
		return ErrNoProject
	case a.state.branch != nil:
		return fmt.Errorf("%w: %q", ErrBranchNamed, a.state.branch.name)
	case a.state.mergeRequest != nil:
		return fmt.Errorf("%w: the source branch of merge request !%d", ErrBranchNamed, a.state.mergeRequest.IID)
	default:
		return nil
	}
}

// beforeOpening checks a merge request can be opened.
func (a *GitlabAPI) beforeOpening(params *godog.Table) error {
	switch {
	case params != nil:
		return errParameters
	case a.state.project == nil:
		return ErrNoProject
	case a.state.mergeRequest != nil:
		return fmt.Errorf("%w: !%d", ErrMergeRequestExists, a.state.mergeRequest.IID)
	default:
		return nil
	}
}

// commitTo makes the scenario's commit on b, creating b first when it is new. A new
// branch must not exist yet: GitLab would commit onto it, and cleanup would then
// delete a branch the scenario did not create.
func (a *GitlabAPI) commitTo(ctx context.Context, b workBranch) (*gl.Commit, error) {
	if b.isNew() {
		_, _, err := a.client.Branches.GetBranch(a.state.project.ID, b.name, gl.WithContext(ctx))
		switch {
		case err == nil:
			return nil, fmt.Errorf("%w: %q", ErrBranchExists, b.name)
		case !errors.Is(err, gl.ErrNotFound):
			return nil, fmt.Errorf("gitlab: branch %q: %w", b.name, err)
		}
	}
	c, err := a.commit(ctx, b.name, b.base)
	if err != nil {
		return nil, err
	}
	if b.isNew() {
		a.state.branch.base = ""
	}
	return c, nil
}

// openMergeRequest opens a merge request from source into target, makes it "the
// merge request", and expects its pipeline.
func (a *GitlabAPI) openMergeRequest(ctx context.Context, source, target string) error {
	opts := &gl.CreateMergeRequestOptions{
		Title:        gl.Ptr("Hecate: " + source + " into " + target),
		SourceBranch: gl.Ptr(source),
		TargetBranch: gl.Ptr(target),
	}
	mr, _, err := a.client.MergeRequests.CreateMergeRequest(a.state.project.ID, opts, gl.WithContext(ctx))
	if err != nil {
		return fmt.Errorf("gitlab: merge request from %q into %q: %w", source, target, err)
	}
	a.state.withResource(Resource{Kind: KindMergeRequest, Project: a.state.project.ID, ID: mr.IID})
	a.state.mergeRequest = mr
	a.expectWorkflow(trigger{mergeRequest: mr.IID, after: timeOf(mr.CreatedAt)})
	return nil
}

// commit makes the scenario's one commit with the staged changes, on branch. When
// start is not empty, the branch is new and created from start. Each change was
// decided when it was staged, against the branch the scenario works on.
func (a *GitlabAPI) commit(ctx context.Context, branch, start string) (*gl.Commit, error) {
	if a.state.committed {
		return nil, ErrSecondCommit
	}
	actions := a.state.Commits()
	if len(actions) == 0 {
		return nil, ErrNoChanges
	}
	opts := &gl.CreateCommitOptions{Branch: gl.Ptr(branch), CommitMessage: gl.Ptr(commitMessage), Actions: actions}
	if start != "" {
		opts.StartBranch = gl.Ptr(start)
	}
	c, _, err := a.client.Commits.CreateCommit(a.state.project.ID, opts, gl.WithContext(ctx))
	if err != nil {
		return nil, fmt.Errorf("gitlab: commit to %q: %w", branch, err)
	}
	if start != "" {
		a.state.withResource(Resource{Kind: KindBranch, Project: a.state.project.ID, Ref: branch})
	} else {
		a.state.withResource(Resource{Kind: KindCommit, Project: a.state.project.ID, Ref: c.ID})
	}
	a.state.Clear()
	a.state.committed = true
	return c, nil
}

// timeOf returns t, or the zero time when GitLab did not report it.
func timeOf(t *time.Time) time.Time {
	if t == nil {
		return time.Time{}
	}
	return *t
}
