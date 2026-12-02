// Package git runs the host's git for the projects Sauron cloned.
package git

import (
	"context"
	"errors"
)

// shortcut: the contract's stubs fail with it until the client is implemented.
var errNotImplemented = errors.New("git: not implemented")

var ErrGit = errors.New("git")

// Runs the host's git: its credential helpers and SSH configuration apply. Every positional argument follows "--", so
// neither a URI nor a ref is read as an option; GIT_TERMINAL_PROMPT=0, so no credential prompt waits. Errors wrap
// ErrGit and carry git's standard error, cut to 8 KiB.
type Client struct{}

func New() *Client {
	return &Client{}
}

// git clone --no-checkout -- <uri> <dir>
func (c *Client) Clone(ctx context.Context, uri, dir string) error {
	return errNotImplemented
}

// git fetch origin -- <ref>; the commit FETCH_HEAD names. A commit id as ref works where the server allows it.
func (c *Client) Fetch(ctx context.Context, dir, ref string) (string, error) {
	return "", errNotImplemented
}

// git reset --hard <commit>, git clean -ffdx, git worktree prune: the working tree is the commit, nothing else.
func (c *Client) Reset(ctx context.Context, dir, commit string) error {
	return errNotImplemented
}

func (c *Client) Head(ctx context.Context, dir string) (string, error) {
	return "", errNotImplemented
}

func (c *Client) AddWorktree(ctx context.Context, dir, path, commit string) error {
	return errNotImplemented
}

func (c *Client) RemoveWorktree(ctx context.Context, dir, path string) error {
	return errNotImplemented
}

// Every file path at commit, '/' separated.
func (c *Client) ListFiles(ctx context.Context, dir, commit string) ([]string, error) {
	return nil, errNotImplemented
}

// git show <commit>:<path>
func (c *Client) Show(ctx context.Context, dir, commit, path string) ([]byte, error) {
	return nil, errNotImplemented
}
