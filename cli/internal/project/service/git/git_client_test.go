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
// and sub/b.feature; second changes a.feature. It serves a clone without blobs through fileURI.
type remote struct {
	uri, fileURI, first, second string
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
	gitIn(t, uri, "config", "uploadpack.allowFilter", "true")
	return remote{uri: uri, fileURI: "file://" + filepath.ToSlash(uri), first: first, second: second}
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

// A clone of r without blobs, fetched at ref.
func (r remote) bloblessClone(t *testing.T, ref string) string {
	t.Helper()
	dir := filepath.Join(t.TempDir(), "clone")
	c := New()
	require.NoError(t, c.Clone(t.Context(), r.fileURI, dir, WithoutBlobs()))
	_, err := c.Fetch(t.Context(), dir, ref)
	require.NoError(t, err)
	return dir
}

func TestClientClone(t *testing.T) {
	r := newRemote(t)
	tests := []struct {
		name          string
		uri           func(string) string
		opts          []CloneOption
		blobless      bool
		noMaintenance bool
		wantErr       string
		wantCause     Cause
	}{
		{name: "clones with no working tree", uri: func(string) string { return r.uri }},
		{name: "without blobs, through a server that filters", uri: func(string) string { return r.fileURI }, opts: []CloneOption{WithoutBlobs()}, blobless: true},
		{name: "a local path ignores the blob filter", uri: func(string) string { return r.uri }, opts: []CloneOption{WithoutBlobs()}},
		{name: "without maintenance, in the clone's configuration", uri: func(string) string { return r.uri }, opts: []CloneOption{WithoutMaintenance()}, noMaintenance: true},
		{name: "refuses a missing repository", uri: func(tmp string) string { return filepath.Join(tmp, "none") }, wantErr: "git: ", wantCause: CauseNotFound},
		{name: "never reads the URI as an option", uri: func(tmp string) string { return "--upload-pack=touch " + filepath.Join(tmp, "pwned") }, wantErr: "git: ", wantCause: CauseNotFound},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Arrange
			tmp := t.TempDir()
			dir := filepath.Join(tmp, "clone")

			// Act
			err := New().Clone(t.Context(), tt.uri(tmp), dir, tt.opts...)

			// Assert
			assert.NoFileExists(t, filepath.Join(tmp, "pwned"))
			if tt.wantErr != "" {
				require.ErrorIs(t, err, ErrGit)
				assert.Contains(t, err.Error(), tt.wantErr)
				assert.Equal(t, tt.wantCause, CauseOf(err))
				return
			}
			require.NoError(t, err)
			assert.DirExists(t, filepath.Join(dir, ".git"))
			assert.NoFileExists(t, filepath.Join(dir, "index.yaml"))
			assert.Equal(t, tt.blobless, missingObjects(t, dir) > 0)
			if tt.noMaintenance {
				assert.Equal(t, "false", gitIn(t, dir, "config", "--local", "maintenance.auto"))
				assert.Equal(t, "0", gitIn(t, dir, "config", "--local", "gc.auto"))
			}
		})
	}
}

func TestClientCloneWithoutBlobsFetchesLazily(t *testing.T) {
	// Arrange
	r := newRemote(t)
	dir := filepath.Join(t.TempDir(), "clone")
	c := New()
	require.NoError(t, c.Clone(t.Context(), r.fileURI, dir, WithoutBlobs()))

	// Act
	commit, fetchErr := c.Fetch(t.Context(), dir, "v1")
	got, showErr := c.Show(t.Context(), dir, r.first, "a.feature")

	// Assert
	require.NoError(t, fetchErr)
	require.NoError(t, showErr)
	assert.Equal(t, r.first, commit)
	assert.Equal(t, "first\n", string(got))
	assert.Equal(t, "true", gitIn(t, dir, "config", "remote.origin.promisor"))
	assert.Equal(t, "blob:none", gitIn(t, dir, "config", "remote.origin.partialclonefilter"))
	assert.Positive(t, missingObjects(t, dir), "the blobs not read stay on the server")
}

func TestClientFetch(t *testing.T) {
	r := newRemote(t)
	tests := []struct {
		name      string
		ref       string
		want      string
		wantErr   string
		wantCause Cause
	}{
		{name: "a branch", ref: "main", want: r.second},
		{name: "a tag", ref: "v1", want: r.first},
		{name: "an annotated tag, peeled to its commit", ref: "v1a", want: r.first},
		{name: "a commit id", ref: r.first, want: r.first},
		{name: "an unknown ref carries git's error and its cause", ref: "nope", wantErr: "couldn't find remote ref nope", wantCause: CauseRef},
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
				if tt.wantCause != "" {
					assert.Equal(t, tt.wantCause, CauseOf(err))
				}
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
	assert.Equal(t, CauseOther, CauseOf(err))
}

func TestClientFetchReadsTheCauseWhateverTheLocale(t *testing.T) {
	// Arrange
	dir := newRemote(t).clone(t, "")
	t.Setenv("LC_ALL", "fr_FR.UTF-8")
	t.Setenv("LANGUAGE", "fr")

	// Act
	_, err := New().Fetch(t.Context(), dir, "nope")

	// Assert
	require.ErrorIs(t, err, ErrGit)
	assert.Equal(t, CauseRef, CauseOf(err))
}

func TestCauseOf(t *testing.T) {
	tests := []struct {
		name   string
		stderr string
		want   Cause
	}{
		{name: "https refuses the credentials", stderr: "remote: Invalid username or password.\nfatal: Authentication failed for 'https://git.example/acme/ci.git/'", want: CauseAuth},
		{name: "https asks for credentials", stderr: "fatal: could not read Username for 'https://git.example': terminal prompts disabled", want: CauseAuth},
		{name: "https forbids", stderr: "fatal: unable to access 'https://git.example/acme/ci.git/': The requested URL returned error: 403", want: CauseAuth},
		{name: "ssh refuses the key", stderr: "git@git.example: Permission denied (publickey).\nfatal: Could not read from remote repository.", want: CauseAuth},
		{name: "ssh does not know the host", stderr: "Host key verification failed.\nfatal: Could not read from remote repository.", want: CauseAuth},
		{name: "https finds no repository", stderr: "fatal: repository 'https://git.example/acme/ci.git/' not found", want: CauseNotFound},
		{name: "the host finds no repository", stderr: "remote: Repository not found.\nfatal: repository 'https://git.example/acme/ci.git/' not found", want: CauseNotFound},
		{name: "ssh finds no repository", stderr: "fatal: 'acme/ci.git' does not appear to be a git repository\nfatal: Could not read from remote repository.", want: CauseNotFound},
		{name: "no folder at a local path", stderr: "fatal: repository '/tmp/none' does not exist", want: CauseNotFound},
		{name: "https answers 404", stderr: "fatal: unable to access 'https://git.example/x/': The requested URL returned error: 404", want: CauseNotFound},
		{name: "the host has no address", stderr: "fatal: unable to access 'https://git.example/x/': Could not resolve host: git.example", want: CauseNetwork},
		{name: "ssh finds no address", stderr: "ssh: Could not resolve hostname git.example: nodename nor servname provided, or not known\nfatal: Could not read from remote repository.", want: CauseNetwork},
		{name: "the host refuses the connection", stderr: "fatal: unable to access 'https://git.example/x/': Failed to connect to git.example port 443 after 3 ms: Couldn't connect to server", want: CauseNetwork},
		{name: "ssh times out", stderr: "ssh: connect to host git.example port 22: Operation timed out\nfatal: Could not read from remote repository.", want: CauseNetwork},
		{name: "no such branch or tag", stderr: "fatal: couldn't find remote ref nope", want: CauseRef},
		{name: "no such branch on clone", stderr: "fatal: Remote branch nope not found in upstream origin", want: CauseRef},
		{name: "no such commit", stderr: "fatal: remote error: upload-pack: not our ref 0123456789012345678901234567890123456789", want: CauseRef},
		{name: "a commit the server does not serve", stderr: "error: Server does not allow request for unadvertised object 0123", want: CauseRef},
		{name: "ssh's closing line alone", stderr: "fatal: Could not read from remote repository.\n\nPlease make sure you have the correct access rights\nand the repository exists.", want: CauseOther},
		{name: "a local permission", stderr: "fatal: could not create work tree dir 'x': Permission denied", want: CauseOther},
		{name: "anything else", stderr: "fatal: not a git repository (or any of the parent directories): .git", want: CauseOther},
		{name: "nothing", want: CauseOther},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Act
			got := causeOf(tt.stderr)

			// Assert
			assert.Equal(t, tt.want, got)
		})
	}
}

func TestCauseOfAnErrorThatIsNotGits(t *testing.T) {
	// Act
	got := CauseOf(checkCommit("main"))

	// Assert
	assert.Equal(t, CauseOther, got)
}

func TestClientFetchBlobs(t *testing.T) {
	r := newRemote(t)
	tests := []struct {
		name    string
		commit  string
		paths   []string
		want    map[string]string
		wantErr bool
	}{
		{
			name: "each blob in one fetch", commit: r.second, paths: []string{"index.yaml", "a.feature", "sub/b.feature"},
			want: map[string]string{"index.yaml": "name: x\n", "a.feature": "second\n", "sub/b.feature": "b\n"},
		},
		{name: "no path fetches nothing", commit: r.second},
		{name: "a missing path carries git's error", commit: r.second, paths: []string{"none"}, wantErr: true},
		{name: "refuses what is not a commit id", commit: "main", paths: []string{"a.feature"}, wantErr: true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Arrange
			dir := r.bloblessClone(t, "main")
			// Show then reads only what is local.
			t.Setenv("GIT_NO_LAZY_FETCH", "1")

			// Act
			err := New().FetchBlobs(t.Context(), dir, tt.commit, tt.paths)

			// Assert
			if tt.wantErr {
				assert.ErrorIs(t, err, ErrGit)
				return
			}
			require.NoError(t, err)
			for file, want := range tt.want {
				got, err := New().Show(t.Context(), dir, tt.commit, file)
				require.NoError(t, err)
				assert.Equal(t, want, string(got))
			}
			assert.Equal(t, r.second, gitIn(t, dir, "rev-parse", "FETCH_HEAD"), "FETCH_HEAD is left as it was")
		})
	}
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

func TestClientChanged(t *testing.T) {
	r := newRemote(t)
	tests := []struct {
		name    string
		edit    func(t *testing.T, dir string)
		want    []string
		wantErr bool
	}{
		{name: "a clean working tree", edit: func(*testing.T, string) {}},
		{name: "an edited, a removed, an untracked and a renamed file", edit: func(t *testing.T, dir string) {
			writeFile(t, filepath.Join(dir, "a.feature"), "edited\n")
			require.NoError(t, os.Remove(filepath.Join(dir, "index.yaml")))
			writeFile(t, filepath.Join(dir, "sub", "c.preset.yaml"), "c\n")
			gitIn(t, dir, "mv", "sub/b.feature", "sub/d.feature")
		}, want: []string{"sub/d.feature", "a.feature", "index.yaml", "sub/c.preset.yaml"}},
		{name: "fails outside a repository", edit: func(t *testing.T, dir string) {
			require.NoError(t, os.RemoveAll(filepath.Join(dir, ".git")))
		}, wantErr: true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Arrange
			dir := r.clone(t, "main")
			require.NoError(t, New().Reset(t.Context(), dir, r.second))
			tt.edit(t, dir)

			// Act
			got, err := New().Changed(t.Context(), dir)

			// Assert
			if tt.wantErr {
				assert.ErrorIs(t, err, ErrGit)
				return
			}
			require.NoError(t, err)
			assert.ElementsMatch(t, tt.want, got)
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

// The objects the clone lacks, which a clone without blobs fetches when it reads them.
func missingObjects(t *testing.T, dir string) int {
	t.Helper()
	return strings.Count(gitIn(t, dir, "rev-list", "--objects", "--missing=print", "--all"), "\n?")
}

// Runs git for a fixture, with an identity and no signing whatever the host's configuration says.
func gitIn(t testing.TB, dir string, args ...string) string {
	t.Helper()
	args = append([]string{"-c", "user.name=t", "-c", "user.email=t@t", "-c", "commit.gpgsign=false", "-c", "tag.gpgsign=false"}, args...)
	cmd := exec.CommandContext(t.Context(), "git", args...)
	cmd.Dir = dir
	out, err := cmd.CombinedOutput()
	require.NoError(t, err, string(out))
	return strings.TrimSpace(string(out))
}

func writeFile(t testing.TB, path, content string) {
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
