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
	"slices"
	"strings"
)

// The most of git's standard error an error carries.
const maxStderr = 8 << 10

var ErrGit = errors.New("git")

// A full SHA-1 or SHA-256 object id: what Fetch returns, and all a commit argument may be, so none reads as an option.
var commitID = regexp.MustCompile(`^[0-9a-f]{40}([0-9a-f]{24})?$`)

type client struct{}

func New() Client {
	return &client{}
}

type cloneOptions struct {
	withoutBlobs       bool
	withoutMaintenance bool
}

// --filter=blob:none: a blob is fetched when it is first read. A plain local path ignores it and clones in full, as
// does a server without filter support.
func WithoutBlobs() CloneOption {
	return func(o *cloneOptions) { o.withoutBlobs = true }
}

// Turns off git's automatic maintenance in the clone's own configuration, so a clone removed right after use is not
// written to by a background gc while it is being removed.
func WithoutMaintenance() CloneOption {
	return func(o *cloneOptions) { o.withoutMaintenance = true }
}

func (c *client) Clone(ctx context.Context, uri, dir string, opts ...CloneOption) error {
	var o cloneOptions
	for _, opt := range opts {
		opt(&o)
	}
	args := []string{"clone", "--quiet", "--no-checkout"}
	if o.withoutBlobs {
		args = append(args, "--filter=blob:none")
	}
	if o.withoutMaintenance {
		args = append(args, "-c", "maintenance.auto=false", "-c", "gc.auto=0")
	}
	_, err := c.run(ctx, "", append(args, "--", uri, dir)...)
	return err
}

func (c *client) Fetch(ctx context.Context, dir, ref string) (string, error) {
	if _, err := c.run(ctx, dir, "fetch", "--quiet", "--", "origin", ref); err != nil {
		return "", err
	}
	return c.revParse(ctx, dir, "FETCH_HEAD^{commit}")
}

func (c *client) FetchBlobs(ctx context.Context, dir, commit string, paths []string) error {
	if err := checkCommit(commit); err != nil {
		return err
	}
	if len(paths) == 0 {
		// git fetch with no object would fetch the remote's default refspec.
		return nil
	}
	revs := make([]string, len(paths))
	for i, p := range paths {
		revs[i] = commit + ":" + p
	}
	// Resolving <commit>:<path> reads only trees; each rev starts with the commit id, so none reads as an option.
	out, err := c.run(ctx, dir, append([]string{"rev-parse"}, revs...)...)
	if err != nil {
		return err
	}
	_, err = c.run(ctx, dir, append([]string{"fetch", "--quiet", "--no-tags", "--no-write-fetch-head", "--", "origin"}, strings.Fields(string(out))...)...)
	return err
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

func (c *client) Changed(ctx context.Context, dir string) ([]string, error) {
	out, err := c.run(ctx, dir, "--no-optional-locks", "status", "--porcelain=v1", "-z", "--untracked-files=all")
	if err != nil {
		return nil, err
	}
	var paths []string
	entries := strings.Split(string(out), "\x00")
	for i := 0; i < len(entries); i++ {
		entry := entries[i]
		if len(entry) < 4 {
			continue
		}
		paths = append(paths, entry[3:])
		// A rename or a copy is followed by the path it came from.
		if entry[0] == 'R' || entry[0] == 'C' {
			i++
		}
	}
	return paths, nil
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
	// LC_ALL=C: causeOf reads git's standard error, which a locale would translate.
	cmd.Env = append(childEnv(), "GIT_TERMINAL_PROMPT=0", "LC_ALL=C")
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
	cause := causeOf(msg)
	if len(msg) > maxStderr {
		msg = strings.ToValidUTF8(msg[:maxStderr], "")
	}
	return nil, &failure{cause: cause, msg: msg}
}

// A failure of git itself, with what its standard error says of the cause.
type failure struct {
	cause Cause
	msg   string
}

func (f *failure) Error() string {
	return ErrGit.Error() + ": " + f.msg
}

func (f *failure) Unwrap() error {
	return ErrGit
}

// What made git fail; CauseOther for an error git's standard error does not explain, as a cancelled command.
func CauseOf(err error) Cause {
	if f, ok := errors.AsType[*failure](err); ok {
		return f.cause
	}
	return CauseOther
}

// Phrases of git, of its HTTP transport and of ssh, in the C locale and lower case; the first cause with a match wins.
// The line ssh ends every failure with ("Could not read from remote repository") names no cause, so it is in none.
var causePhrases = []struct {
	cause   Cause
	phrases []string
}{
	{CauseAuth, []string{
		"authentication failed", "could not read username", "could not read password", "permission denied (",
		"terminal prompts disabled", "returned error: 401", "returned error: 403", "host key verification failed",
	}},
	{CauseNetwork, []string{
		"could not resolve host", "failed to connect to", "couldn't connect to server", "connection refused",
		"connection timed out", "operation timed out", "network is unreachable", "no route to host", "connection reset",
	}},
	{CauseRef, []string{
		"couldn't find remote ref", "not our ref", "not found in upstream", "unadvertised object",
	}},
	{CauseNotFound, []string{
		"repository not found", "does not appear to be a git repository", "returned error: 404",
		"fatal: repository '",
	}},
}

func causeOf(stderr string) Cause {
	stderr = strings.ToLower(stderr)
	for _, c := range causePhrases {
		if slices.ContainsFunc(c.phrases, func(p string) bool { return strings.Contains(stderr, p) }) {
			return c.cause
		}
	}
	return CauseOther
}

// The host's environment without the variables that point git at another repository, so an exported
// GIT_DIR cannot redirect fetch, reset or worktree commands; credential and SSH variables stay.
func childEnv() []string {
	return slices.DeleteFunc(os.Environ(), func(kv string) bool {
		name, _, _ := strings.Cut(kv, "=")
		return slices.Contains(repositoryEnv, name)
	})
}

var repositoryEnv = []string{
	"GIT_DIR", "GIT_WORK_TREE", "GIT_INDEX_FILE", "GIT_OBJECT_DIRECTORY",
	"GIT_ALTERNATE_OBJECT_DIRECTORIES", "GIT_COMMON_DIR", "GIT_NAMESPACE", "GIT_PREFIX",
}

func checkCommit(commit string) error {
	if !commitID.MatchString(commit) {
		return fmt.Errorf("%w: %q is not a commit id", ErrGit, commit)
	}
	return nil
}
