package git

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// A bare repository with two commits on main: first (tagged v1, and annotated v1a) holds index.yaml, a.feature
// and sub/b.feature; second changes a.feature.
type remote struct {
	uri, first, second string
}

func newRemote(t *testing.T) remote {
	t.Helper()
	root := t.TempDir()
	work := filepath.Join(root, "work")
	uri := filepath.Join(root, "remote.git")
	gitIn(t, "", "init", "-q", "-b", "main", work)
	writeFile(t, filepath.Join(work, "index.yaml"), "name: x\n")
	writeFile(t, filepath.Join(work, "a.feature"), "first\n")
	writeFile(t, filepath.Join(work, "sub", "b.feature"), "b\n")
	gitIn(t, work, "add", ".")
	gitIn(t, work, "commit", "-q", "-m", "first")
	gitIn(t, work, "tag", "v1")
	gitIn(t, work, "tag", "-a", "v1a", "-m", "annotated")
	first := gitIn(t, work, "rev-parse", "HEAD")
	writeFile(t, filepath.Join(work, "a.feature"), "second\n")
	gitIn(t, work, "commit", "-q", "-am", "second")
	second := gitIn(t, work, "rev-parse", "HEAD")
	gitIn(t, "", "clone", "-q", "--bare", work, uri)
	return remote{uri: uri, first: first, second: second}
}

// A clone of r with no working tree, fetched at ref when ref is not "".
func (r remote) clone(t *testing.T, ref string) string {
	t.Helper()
	dir := filepath.Join(t.TempDir(), "clone")
	c := New()
	require.NoError(t, c.Clone(t.Context(), r.uri, dir))
	if ref != "" {
		_, err := c.Fetch(t.Context(), dir, ref)
		require.NoError(t, err)
	}
	return dir
}

func TestClientClone(t *testing.T) {
	r := newRemote(t)
	tests := []struct {
		name    string
		uri     func(string) string
		wantErr string
	}{
		{name: "clones with no working tree", uri: func(string) string { return r.uri }},
		{name: "refuses a missing repository", uri: func(tmp string) string { return filepath.Join(tmp, "none") }, wantErr: "git: "},
		{name: "never reads the URI as an option", uri: func(tmp string) string { return "--upload-pack=touch " + filepath.Join(tmp, "pwned") }, wantErr: "git: "},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Arrange
			tmp := t.TempDir()
			dir := filepath.Join(tmp, "clone")

			// Act
			err := New().Clone(t.Context(), tt.uri(tmp), dir)

			// Assert
			assert.NoFileExists(t, filepath.Join(tmp, "pwned"))
			if tt.wantErr != "" {
				require.ErrorIs(t, err, ErrGit)
				assert.Contains(t, err.Error(), tt.wantErr)
				return
			}
			require.NoError(t, err)
			assert.DirExists(t, filepath.Join(dir, ".git"))
			assert.NoFileExists(t, filepath.Join(dir, "index.yaml"))
		})
	}
}

func TestClientFetch(t *testing.T) {
	r := newRemote(t)
	tests := []struct {
		name    string
		ref     string
		want    string
		wantErr string
	}{
		{name: "a branch", ref: "main", want: r.second},
		{name: "a tag", ref: "v1", want: r.first},
		{name: "an annotated tag, peeled to its commit", ref: "v1a", want: r.first},
		{name: "a commit id", ref: r.first, want: r.first},
		{name: "an unknown ref carries git's error", ref: "nope", wantErr: "couldn't find remote ref nope"},
		{name: "never reads the ref as an option", ref: "--upload-pack=touch pwned", wantErr: "git: "},
		{name: "cuts git's error to 8 KiB", ref: strings.Repeat("r", 3*maxStderr), wantErr: "git: "},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Arrange
			dir := r.clone(t, "")

			// Act
			got, err := New().Fetch(t.Context(), dir, tt.ref)

			// Assert
			assert.NoFileExists(t, filepath.Join(dir, "pwned"))
			if tt.wantErr != "" {
				require.ErrorIs(t, err, ErrGit)
				assert.Contains(t, err.Error(), tt.wantErr)
				assert.LessOrEqual(t, len(err.Error()), len("git: ")+maxStderr)
				return
			}
			require.NoError(t, err)
			assert.Equal(t, tt.want, got)
		})
	}
}

func TestClientFetchCancelled(t *testing.T) {
	// Arrange
	dir := newRemote(t).clone(t, "")
	ctx, cancel := context.WithCancel(t.Context())
	cancel()

	// Act
	_, err := New().Fetch(ctx, dir, "main")

	// Assert
	require.ErrorIs(t, err, ErrGit)
	assert.ErrorIs(t, err, context.Canceled)
}

func TestClientReset(t *testing.T) {
	r := newRemote(t)
	tests := []struct {
		name    string
		commit  string
		want    string
		wantErr bool
	}{
		{name: "the working tree becomes the first commit", commit: r.first, want: "first\n"},
		{name: "the working tree becomes the second commit", commit: r.second, want: "second\n"},
		{name: "refuses what is not a commit id", commit: "--hard", wantErr: true},
		{name: "refuses an unknown commit", commit: strings.Repeat("0", 40), wantErr: true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Arrange
			dir := r.clone(t, "main")
			c := New()
			require.NoError(t, c.Reset(t.Context(), dir, r.second))
			writeFile(t, filepath.Join(dir, "a.feature"), "edited\n")
			writeFile(t, filepath.Join(dir, "untracked", "c.feature"), "c\n")

			// Act
			err := c.Reset(t.Context(), dir, tt.commit)

			// Assert
			if tt.wantErr {
				assert.ErrorIs(t, err, ErrGit)
				return
			}
			require.NoError(t, err)
			assert.Equal(t, tt.want, readFile(t, filepath.Join(dir, "a.feature")))
			assert.NoDirExists(t, filepath.Join(dir, "untracked"))
			head, err := c.Head(t.Context(), dir)
			require.NoError(t, err)
			assert.Equal(t, tt.commit, head)
		})
	}
}

func TestClientHead(t *testing.T) {
	r := newRemote(t)
	tests := []struct {
		name    string
		dir     func(t *testing.T) string
		want    string
		wantErr bool
	}{
		{name: "the commit the clone is reset to", dir: func(t *testing.T) string {
			dir := r.clone(t, "v1")
			require.NoError(t, New().Reset(t.Context(), dir, r.first))
			return dir
		}, want: r.first},
		{name: "fails outside a repository", dir: func(t *testing.T) string { return t.TempDir() }, wantErr: true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Arrange
			dir := tt.dir(t)

			// Act
			got, err := New().Head(t.Context(), dir)

			// Assert
			if tt.wantErr {
				assert.ErrorIs(t, err, ErrGit)
				return
			}
			require.NoError(t, err)
			assert.Equal(t, tt.want, got)
		})
	}
}

func TestClientAddWorktree(t *testing.T) {
	r := newRemote(t)
	tests := []struct {
		name    string
		commit  string
		want    string
		wantErr bool
	}{
		{name: "checks out the commit", commit: r.first, want: "first\n"},
		{name: "an unknown commit leaves no folder", commit: strings.Repeat("0", 40), wantErr: true},
		{name: "refuses what is not a commit id", commit: "-b", wantErr: true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Arrange
			dir := r.clone(t, "main")
			path := filepath.Join(t.TempDir(), "execution", "worktree")

			// Act
			err := New().AddWorktree(t.Context(), dir, path, tt.commit)

			// Assert
			if tt.wantErr {
				assert.ErrorIs(t, err, ErrGit)
				assert.NoDirExists(t, path)
				return
			}
			require.NoError(t, err)
			assert.Equal(t, tt.want, readFile(t, filepath.Join(path, "a.feature")))
		})
	}
}

func TestClientRemoveWorktree(t *testing.T) {
	r := newRemote(t)
	tests := []struct {
		name   string
		before func(t *testing.T, path string)
	}{
		{name: "removes an edited worktree", before: func(t *testing.T, path string) {
			writeFile(t, filepath.Join(path, "a.feature"), "edited\n")
		}},
		{name: "forgets a worktree whose folder is gone", before: func(t *testing.T, path string) {
			require.NoError(t, os.RemoveAll(path))
		}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Arrange
			dir := r.clone(t, "main")
			path := filepath.Join(t.TempDir(), "worktree")
			c := New()
			require.NoError(t, c.AddWorktree(t.Context(), dir, path, r.second))
			tt.before(t, path)

			// Act
			err := c.RemoveWorktree(t.Context(), dir, path)

			// Assert
			require.NoError(t, err)
			assert.NoDirExists(t, path)
			assert.NotContains(t, gitIn(t, dir, "worktree", "list"), path)
		})
	}
}

func TestClientListFiles(t *testing.T) {
	r := newRemote(t)
	tests := []struct {
		name    string
		commit  string
		want    []string
		wantErr bool
	}{
		{name: "every file at the commit", commit: r.first, want: []string{"a.feature", "index.yaml", "sub/b.feature"}},
		{name: "refuses what is not a commit id", commit: "HEAD", wantErr: true},
		{name: "refuses an unknown commit", commit: strings.Repeat("0", 40), wantErr: true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Arrange
			dir := r.clone(t, "main")

			// Act
			got, err := New().ListFiles(t.Context(), dir, tt.commit)

			// Assert
			if tt.wantErr {
				assert.ErrorIs(t, err, ErrGit)
				return
			}
			require.NoError(t, err)
			assert.Equal(t, tt.want, got)
		})
	}
}

func TestClientShow(t *testing.T) {
	r := newRemote(t)
	tests := []struct {
		name    string
		commit  string
		path    string
		want    string
		wantErr bool
	}{
		{name: "a file at the first commit", commit: r.first, path: "a.feature", want: "first\n"},
		{name: "a file at the second commit", commit: r.second, path: "a.feature", want: "second\n"},
		{name: "a file in a folder", commit: r.first, path: "sub/b.feature", want: "b\n"},
		{name: "a folder is not a file", commit: r.first, path: "sub", wantErr: true},
		{name: "a missing file", commit: r.first, path: "none", wantErr: true},
		{name: "refuses what is not a commit id", commit: "--batch", path: "a.feature", wantErr: true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Arrange
			dir := r.clone(t, "main")

			// Act
			got, err := New().Show(t.Context(), dir, tt.commit, tt.path)

			// Assert
			if tt.wantErr {
				assert.ErrorIs(t, err, ErrGit)
				return
			}
			require.NoError(t, err)
			assert.Equal(t, tt.want, string(got))
		})
	}
}

func TestClientIgnoresRepositoryEnvironment(t *testing.T) {
	// Arrange
	r := newRemote(t)
	dir := r.clone(t, "main")
	decoy := filepath.Join(t.TempDir(), "decoy")
	gitIn(t, "", "init", "-q", "-b", "main", decoy)
	writeFile(t, filepath.Join(decoy, "x"), "x\n")
	gitIn(t, decoy, "add", ".")
	gitIn(t, decoy, "commit", "-q", "-m", "decoy")
	t.Setenv("GIT_DIR", filepath.Join(decoy, ".git"))
	t.Setenv("GIT_WORK_TREE", decoy)

	// Act
	head, err := New().Head(t.Context(), dir)

	// Assert
	require.NoError(t, err)
	assert.Equal(t, r.second, head)
}

// Runs git for a fixture, with an identity and no signing whatever the host's configuration says.
func gitIn(t *testing.T, dir string, args ...string) string {
	t.Helper()
	args = append([]string{"-c", "user.name=t", "-c", "user.email=t@t", "-c", "commit.gpgsign=false", "-c", "tag.gpgsign=false"}, args...)
	cmd := exec.CommandContext(t.Context(), "git", args...)
	cmd.Dir = dir
	out, err := cmd.CombinedOutput()
	require.NoError(t, err, string(out))
	return strings.TrimSpace(string(out))
}

func writeFile(t *testing.T, path, content string) {
	t.Helper()
	require.NoError(t, os.MkdirAll(filepath.Dir(path), 0o750))
	require.NoError(t, os.WriteFile(path, []byte(content), 0o600))
}

func readFile(t *testing.T, path string) string {
	t.Helper()
	data, err := os.ReadFile(path)
	require.NoError(t, err)
	return string(data)
}
