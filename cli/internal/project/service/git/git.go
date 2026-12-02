// Package git runs the host's git for the projects Sauron cloned.
package git

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"regexp"
	"strings"
)

// The most of git's standard error an error carries.
const maxStderr = 8 << 10

var ErrGit = errors.New("git")

// A full SHA-1 or SHA-256 object id: what Fetch returns, and all a commit argument may be, so none reads as an option.
var commitID = regexp.MustCompile(`^[0-9a-f]{40}([0-9a-f]{24})?$`)

// Runs the host's git: its credential helpers and SSH configuration apply. Every positional argument follows "--", so
// neither a URI nor a ref is read as an option; GIT_TERMINAL_PROMPT=0, so no credential prompt waits. Errors wrap
// ErrGit and carry git's standard error, cut to 8 KiB. A commit argument must be a full commit id.
type Client interface {
	// git clone --no-checkout -- <uri> <dir>
	Clone(ctx context.Context, uri, dir string) error
	// git fetch -- origin <ref>; the commit FETCH_HEAD names. A commit id as ref works where the server allows it.
	Fetch(ctx context.Context, dir, ref string) (string, error)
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
}

type client struct{}

func New() Client {
	return &client{}
}

func (c *client) Clone(ctx context.Context, uri, dir string) error {
	_, err := c.run(ctx, "", "clone", "--quiet", "--no-checkout", "--", uri, dir)
	return err
}

func (c *client) Fetch(ctx context.Context, dir, ref string) (string, error) {
	if _, err := c.run(ctx, dir, "fetch", "--quiet", "--", "origin", ref); err != nil {
		return "", err
	}
	return c.revParse(ctx, dir, "FETCH_HEAD^{commit}")
}

func (c *client) Reset(ctx context.Context, dir, commit string) error {
	if err := checkCommit(commit); err != nil {
		return err
	}
	for _, args := range [][]string{
		{"reset", "--quiet", "--hard", commit},
		{"clean", "--quiet", "-ffdx"},
		{"worktree", "prune"},
	} {
		if _, err := c.run(ctx, dir, args...); err != nil {
			return err
		}
	}
	return nil
}

func (c *client) Head(ctx context.Context, dir string) (string, error) {
	return c.revParse(ctx, dir, "HEAD^{commit}")
}

func (c *client) AddWorktree(ctx context.Context, dir, path, commit string) error {
	if err := checkCommit(commit); err != nil {
		return err
	}
	_, err := c.run(ctx, dir, "worktree", "add", "--quiet", "--detach", "--", path, commit)
	return err
}

func (c *client) RemoveWorktree(ctx context.Context, dir, path string) error {
	_, err := c.run(ctx, dir, "worktree", "remove", "--force", "--", path)
	return err
}

func (c *client) ListFiles(ctx context.Context, dir, commit string) ([]string, error) {
	if err := checkCommit(commit); err != nil {
		return nil, err
	}
	out, err := c.run(ctx, dir, "ls-tree", "-r", "-z", "--name-only", commit)
	if err != nil {
		return nil, err
	}
	return strings.Split(strings.TrimSuffix(string(out), "\x00"), "\x00"), nil
}

func (c *client) Show(ctx context.Context, dir, commit, path string) ([]byte, error) {
	if err := checkCommit(commit); err != nil {
		return nil, err
	}
	return c.run(ctx, dir, "cat-file", "blob", commit+":"+path)
}

func (c *client) revParse(ctx context.Context, dir, rev string) (string, error) {
	out, err := c.run(ctx, dir, "rev-parse", "--verify", "--quiet", rev)
	if err != nil {
		return "", err
	}
	return strings.TrimSpace(string(out)), nil
}

// Runs git in dir (the process's own folder when "") and returns its standard output.
func (c *client) run(ctx context.Context, dir string, args ...string) ([]byte, error) {
	cmd := exec.CommandContext(ctx, "git", args...)
	cmd.Dir = dir
	cmd.Env = append(os.Environ(), "GIT_TERMINAL_PROMPT=0")
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	out, err := cmd.Output()
	if err == nil {
		return out, nil
	}
	if ctx.Err() != nil {
		return nil, fmt.Errorf("%w: %w", ErrGit, ctx.Err())
	}
	msg := strings.TrimSpace(stderr.String())
	if msg == "" {
		msg = err.Error()
	}
	if len(msg) > maxStderr {
		msg = strings.ToValidUTF8(msg[:maxStderr], "")
	}
	return nil, fmt.Errorf("%w: %s", ErrGit, msg)
}

func checkCommit(commit string) error {
	if !commitID.MatchString(commit) {
		return fmt.Errorf("%w: %q is not a commit id", ErrGit, commit)
	}
	return nil
}
