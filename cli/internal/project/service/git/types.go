package git

import "context"

// Runs the host's git: its credential helpers and SSH configuration apply. Every positional argument follows "--", so
// neither a URI nor a ref is read as an option; GIT_TERMINAL_PROMPT=0, so no credential prompt waits. Errors wrap
// ErrGit and carry git's standard error, cut to 8 KiB. A commit argument must be a full commit id.
type Client interface {
	// git clone --no-checkout -- <uri> <dir>
	Clone(ctx context.Context, uri, dir string, opts ...CloneOption) error
	// git fetch -- origin <ref>; the commit FETCH_HEAD names. A commit id as ref works where the server allows it.
	Fetch(ctx context.Context, dir, ref string) (string, error)
	// git fetch -- origin <oid>... of the blob at each path in commit, in one round trip, so a clone without blobs then
	// reads them locally. FETCH_HEAD is left as it was.
	FetchBlobs(ctx context.Context, dir, commit string, paths []string) error
	// git reset --hard <commit>, git clean -ffdx, git worktree prune: the working tree is the commit, nothing else.
	Reset(ctx context.Context, dir, commit string) error
	Head(ctx context.Context, dir string) (string, error)
	// A failed add leaves no folder at path: git checks the commit before it makes one.
	AddWorktree(ctx context.Context, dir, path, commit string) error
	// Also forgets a worktree whose folder is already gone.
	RemoveWorktree(ctx context.Context, dir, path string) error
	// Every file path at commit, '/' separated.
	ListFiles(ctx context.Context, dir, commit string) ([]string, error)
	// The bytes of the file at path in commit, as stored: git cat-file blob <commit>:<path>.
	Show(ctx context.Context, dir, commit, path string) ([]byte, error)
	// Every path of the working tree that differs from HEAD, untracked ones included, '/' separated; it takes no
	// lock of git's, so it never fails a fetch that runs at once.
	Changed(ctx context.Context, dir string) ([]string, error)
}

type CloneOption func(*cloneOptions)

// What made git fail, as far as its standard error says; the API's GitFailureCause.
type Cause string

const (
	// The repository refused this machine's credentials.
	CauseAuth Cause = "AUTH"
	// No repository is at the URI.
	CauseNotFound Cause = "NOT_FOUND"
	// The repository's host could not be reached, or did not answer in time.
	CauseNetwork Cause = "NETWORK"
	// The repository has no such branch, tag or commit.
	CauseRef   Cause = "REF"
	CauseOther Cause = "OTHER"
)
