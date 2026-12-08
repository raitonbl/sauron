package lifecycle

import (
	"context"
	"time"

	"github.com/raitonbl/sauron/plugin-sdk/step"
)

type PendingBranch interface {
	RequireBranchCreated() error
}

// The errors of a WorktreeHost carry the provider's prefix, except Read's: the Worktree prefixes them with what it was
// reading.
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

type Change struct {
	Path    string
	Content string
	// The file as it was when first staged: a later change to the file keeps them.
	Exists  bool
	Version string
}

type Commit struct {
	SHA string
	// The commit's page on the host.
	URL string
	// By the host's clock.
	At time.Time
}

type File struct {
	Exists bool
	// Empty for Stat.
	Content string
	// For a host that guards its commits, such as GitLab's last commit ID; empty otherwise.
	Version string
}

// The errors of a RunRecorder carry the provider's prefix.
type RunRecorder[ID comparable] interface {
	// It fails when no run can be found at all, such as before the scenario named its
	// project.
	Require() error
	// Notes a run the scenario caused, for cleanup.
	Record(id ID)
}

// For a Git engine, whose runs Git events cause.
type RunFinder[ID comparable, Query any] interface {
	RunRecorder[ID]
	QueryFor(ref step.GitRef) Query
	Find(ctx context.Context, t Query) ([]RunCandidate[ID], error)
}

type RunCandidate[ID comparable] struct {
	ID   ID
	Name string
	URL  string
	// The run's number within its project or workflow; 0 when the engine numbers none.
	IID int64
}
