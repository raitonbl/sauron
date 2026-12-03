package github

import (
	"encoding/base64"
	"errors"
	"fmt"
	"net/http"
	"testing"
	"time"

	gh "github.com/google/go-github/v93/github"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/raitonbl/sauron/plugin-sdk/step"

	"github.com/raitonbl/sauron/cli/internal/execution/integration/service/lifecycle"
)

const parentSHA = "0ld"

var (
	committed = time.Date(2026, 11, 21, 10, 0, 0, 0, time.UTC)
	changes   = []lifecycle.Change{{Path: "VERSION", Content: "1.0.0"}, {Path: "README.md", Content: "hello"}}
)

func expectBranch(f *mockedGitHub, branch string, exists bool) {
	if exists {
		f.on("GET", "/git/ref/heads/"+branch, http.StatusOK, map[string]any{"object": map[string]any{"sha": parentSHA}})
		return
	}
	f.on("GET", "/git/ref/heads/"+branch, http.StatusNotFound, notFound)
}

const commitURL = "https://github.com/group/x/commit/" + testSHA

func expectCommit(t *testing.T, f *mockedGitHub, from string, want []lifecycle.Change) {
	f.on("GET", "/git/ref/heads/"+from, http.StatusOK, map[string]any{"object": map[string]any{"sha": parentSHA}})
	f.on("GET", "/git/commits/"+parentSHA, http.StatusOK, map[string]any{"sha": parentSHA, "tree": map[string]any{"sha": "tree0"}})
	f.respond("POST", "/git/trees", func(r *http.Request) (*http.Response, error) {
		var body struct {
			BaseTree string `json:"base_tree"`
			Tree     []struct {
				Path, Mode, Type, Content string
			} `json:"tree"`
		}
		decode(t, r, &body)
		assert.Equal(t, "tree0", body.BaseTree)
		got := make([]lifecycle.Change, 0, len(body.Tree))
		for _, e := range body.Tree {
			assert.Equal(t, "100644", e.Mode)
			got = append(got, lifecycle.Change{Path: e.Path, Content: e.Content})
		}
		assert.Equal(t, want, got)
		return jsonResponse(http.StatusCreated, map[string]any{"sha": "tree1"})(r)
	})
	f.respond("POST", "/git/commits", func(r *http.Request) (*http.Response, error) {
		var body struct {
			Message string   `json:"message"`
			Tree    string   `json:"tree"`
			Parents []string `json:"parents"`
		}
		decode(t, r, &body)
		assert.Equal(t, commitMessage, body.Message)
		assert.Equal(t, "tree1", body.Tree)
		assert.Equal(t, []string{parentSHA}, body.Parents)
		return jsonResponse(http.StatusCreated, map[string]any{"sha": testSHA, "html_url": commitURL, "committer": map[string]any{"date": committed}})(r)
	})
}

func expectPush(t *testing.T, f *mockedGitHub, branch string) {
	f.respond("PATCH", "/git/refs/heads/"+branch, func(r *http.Request) (*http.Response, error) {
		var body gh.UpdateRef
		decode(t, r, &body)
		assert.Equal(t, testSHA, body.SHA)
		assert.Nil(t, body.Force, "a branch only moves forward")
		return jsonResponse(http.StatusOK, map[string]any{"ref": "refs/heads/" + branch})(r)
	})
}

func expectNewRef(t *testing.T, f *mockedGitHub, branch string) {
	f.respond("POST", "/git/refs", func(r *http.Request) (*http.Response, error) {
		var body gh.CreateRef
		decode(t, r, &body)
		assert.Equal(t, gh.CreateRef{Ref: "refs/heads/" + branch, SHA: testSHA}, body)
		return jsonResponse(http.StatusCreated, map[string]any{"ref": body.Ref})(r)
	})
}

func TestWorktreeHostBranchExists(t *testing.T) {
	tests := []struct {
		name   string
		status int
		want   bool
	}{
		{name: "it exists", status: http.StatusOK, want: true},
		{name: "it does not", status: http.StatusNotFound},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Arrange
			r, f := newRepository(t)
			f.on("GET", "/git/ref/heads/develop", tt.status, map[string]any{"object": map[string]any{"sha": parentSHA}})

			// Act
			got, err := worktreeHost{r}.BranchExists(t.Context(), "develop")

			// Assert
			require.NoError(t, err)
			assert.Equal(t, tt.want, got)
		})
	}
}

func TestWorktreeHostBranchExistsFails(t *testing.T) {
	// Arrange
	r, f := newRepository(t)
	f.on("GET", "/git/ref/heads/develop", http.StatusInternalServerError, failure)

	// Act
	_, err := worktreeHost{r}.BranchExists(t.Context(), "develop")

	// Assert
	require.ErrorContains(t, err, `github: branch "develop"`)
}

func TestWorktreeHostMergeRequest(t *testing.T) {
	opened := committed.Add(-time.Hour)
	tests := []struct {
		name  string
		state string
		want  lifecycle.MergeRequest
	}{
		{name: "an open pull request", state: "open", want: lifecycle.MergeRequest{ID: 42, SourceBranch: "feature", Open: true, State: "open", HeadSHA: testSHA, OpenedAt: opened}},
		{name: "a closed one", state: "closed", want: lifecycle.MergeRequest{ID: 42, SourceBranch: "feature", State: "closed", HeadSHA: testSHA, OpenedAt: opened}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Arrange
			r, f := newRepository(t)
			f.on("GET", "/pulls/42", http.StatusOK, map[string]any{"number": 42, "state": tt.state, "created_at": opened, "head": map[string]any{"ref": "feature", "sha": testSHA}})

			// Act
			got, err := worktreeHost{r}.MergeRequest(t.Context(), 42)

			// Assert
			require.NoError(t, err)
			assert.Equal(t, tt.want, got)
		})
	}
}

func TestWorktreeHostOpenMergeRequest(t *testing.T) {
	// Arrange
	r, f := newRepository(t)
	f.respond("POST", "/pulls", func(req *http.Request) (*http.Response, error) {
		var body gh.CreatePullRequest
		decode(t, req, &body)
		assert.Equal(t, gh.CreatePullRequest{Title: new("Sauron: develop into main"), Head: "develop", Base: "main"}, body)
		return jsonResponse(http.StatusCreated, map[string]any{"number": 12, "state": "open", "created_at": committed, "head": map[string]any{"ref": "develop", "sha": testSHA}})(req)
	})

	// Act
	got, err := worktreeHost{r}.OpenMergeRequest(t.Context(), "develop", "main")

	// Assert
	require.NoError(t, err)
	assert.Equal(t, lifecycle.MergeRequest{ID: 12, SourceBranch: "develop", Open: true, State: "open", HeadSHA: testSHA, OpenedAt: committed}, got)
	expectClosed(t, f, 12)
	require.NoError(t, r.Cleanup(t.Context(), lifecycle.UndoOptions{MergeRequests: true}), "cleanup closes the pull request")
}

func TestWorktreeHostRead(t *testing.T) {
	tests := []struct {
		name    string
		status  int
		body    any
		want    lifecycle.File
		wantErr error
		wantMsg string
	}{
		{
			name: "a file",
			body: map[string]any{"type": "file", "path": "VERSION", "encoding": "base64", "content": base64.StdEncoding.EncodeToString([]byte("1.0.0"))},
			want: lifecycle.File{Exists: true, Content: "1.0.0"},
		},
		{name: "a directory", body: []map[string]any{{"type": "file", "path": "VERSION/a"}}, wantErr: lifecycle.ErrNotAFile},
		{name: "a file that does not exist", status: http.StatusNotFound, body: map[string]any{"message": "Not Found"}, wantErr: lifecycle.ErrFileNotFound},
		{name: "a server error", status: http.StatusBadGateway, body: map[string]any{"message": "bad gateway"}, wantMsg: `file "VERSION" on "develop"`},
		{
			name:    "a file too large for its content to come with it",
			body:    map[string]any{"type": "file", "path": "VERSION", "encoding": "none", "content": ""},
			wantMsg: `file "VERSION" on "develop"`,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Arrange
			r, f := newRepository(t)
			status := tt.status
			if status == 0 {
				status = http.StatusOK
			}
			f.respond("GET", "/contents/VERSION", func(req *http.Request) (*http.Response, error) {
				assert.Equal(t, "develop", req.URL.Query().Get("ref"))
				return jsonResponse(status, tt.body)(req)
			})

			// Act
			got, err := worktreeHost{r}.Read(t.Context(), "VERSION", "develop")

			// Assert
			if tt.wantMsg != "" {
				require.ErrorContains(t, err, tt.wantMsg)
				assert.NotErrorIs(t, err, lifecycle.ErrFileNotFound)
			} else {
				require.ErrorIs(t, err, tt.wantErr)
			}
			assert.Equal(t, tt.want, got)
		})
	}
}

func TestWorktreeHostCommit(t *testing.T) {
	tests := []struct {
		name     string
		start    string
		setup    func(*testing.T, *mockedGitHub)
		wantUndo func(*mockedGitHub)
	}{
		{
			name: "on an existing branch, moved forward, which cleanup leaves alone",
			setup: func(t *testing.T, f *mockedGitHub) {
				expectCommit(t, f, "develop", changes)
				expectPush(t, f, "develop")
			},
			wantUndo: func(*mockedGitHub) {},
		},
		{
			name:  "creating the branch over its start, which cleanup deletes",
			start: "main",
			setup: func(t *testing.T, f *mockedGitHub) {
				expectCommit(t, f, "main", changes)
				expectNewRef(t, f, "develop")
			},
			wantUndo: func(f *mockedGitHub) { f.on("DELETE", "/git/refs/heads/develop", http.StatusNoContent, nil) },
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Arrange
			r, f := newRepository(t)
			tt.setup(t, f)

			// Act
			got, err := worktreeHost{r}.Commit(t.Context(), "develop", tt.start, commitMessage, changes)

			// Assert
			require.NoError(t, err)
			assert.Equal(t, lifecycle.Commit{SHA: testSHA, URL: commitURL, At: committed}, got)
			tt.wantUndo(f)
			require.NoError(t, r.Cleanup(t.Context(), lifecycle.UndoOptions{}))
		})
	}
}

func TestWorktreeHostCommitRejectedWhenTheBranchMoved(t *testing.T) {
	// Arrange
	r, f := newRepository(t)
	expectCommit(t, f, "develop", changes)
	f.on("PATCH", "/git/refs/heads/develop", http.StatusUnprocessableEntity, map[string]any{"message": "Update is not a fast forward"})

	// Act
	_, err := worktreeHost{r}.Commit(t.Context(), "develop", "", commitMessage, changes)

	// Assert
	require.ErrorContains(t, err, `github: push to "develop"`)
	require.NoError(t, r.Cleanup(t.Context(), lifecycle.UndoOptions{}), "nothing to undo")
}

func TestRepositoryStagesAndCommitsThroughTheWorktree(t *testing.T) {
	// Arrange
	s := openState(t)
	r, f := newRepositoryOn(t, s)
	expectBranch(f, "sauron/feature", false)
	expectCommit(t, f, "main", []lifecycle.Change{{Path: "VERSION", Content: "2.0.0"}})
	expectNewRef(t, f, "sauron/feature")
	ctx := t.Context()

	// Act
	_, err1 := r.NewBranch(ctx, "sauron/feature", "main")
	_, err2 := r.FileIsStagedWith(ctx, "VERSION", step.DocString{Content: "2.0.0"})
	_, err3 := r.CommitIsPushed(ctx)

	// Assert
	require.NoError(t, errors.Join(err1, err2, err3))
	ref, _ := s.GitRef()
	assert.Equal(t, step.GitRef{Branch: "sauron/feature", SHA: testSHA, Event: step.EventPush, At: committed}, ref)
	f.on("DELETE", "/git/refs/heads/sauron/feature", http.StatusNoContent, nil)
	require.NoError(t, r.Cleanup(t.Context(), lifecycle.UndoOptions{}), "cleanup deletes the new branch")
}

func TestRepositoryCleanupClosesPullRequestsOnlyWhenAsked(t *testing.T) {
	tests := []struct {
		name       string
		opts       lifecycle.UndoOptions
		wantClosed int
	}{
		{name: "the pull request is closed when asked", opts: lifecycle.UndoOptions{MergeRequests: true}, wantClosed: 1},
		{name: "the pull request is left open otherwise, and the branch is still deleted", opts: lifecycle.UndoOptions{}, wantClosed: 0},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Arrange
			r, f := newRepository(t)
			expectCommit(t, f, "main", changes)
			expectNewRef(t, f, "develop")
			f.on("POST", "/pulls", http.StatusCreated, map[string]any{"number": 12})
			closed, deleted := 0, 0
			f.respond("PATCH", "/pulls/12", func(r *http.Request) (*http.Response, error) {
				closed++
				return jsonResponse(http.StatusOK, map[string]any{"number": 12, "state": "closed"})(r)
			})
			f.respond("DELETE", "/git/refs/heads/develop", func(r *http.Request) (*http.Response, error) {
				deleted++
				return jsonResponse(http.StatusNoContent, nil)(r)
			})
			_, err := worktreeHost{r}.Commit(t.Context(), "develop", "main", commitMessage, changes)
			require.NoError(t, err)
			_, err = worktreeHost{r}.OpenMergeRequest(t.Context(), "develop", "main")
			require.NoError(t, err)

			// Act
			err = r.Cleanup(t.Context(), tt.opts)

			// Assert
			require.NoError(t, err)
			assert.Equal(t, tt.wantClosed, closed)
			assert.Equal(t, 1, deleted, "branches are always deleted")
		})
	}
}

func TestRepositoryCleanupFails(t *testing.T) {
	tests := []struct {
		name     string
		setup    func(*testing.T, *mockedGitHub)
		wantMsgs []string
	}{
		{
			name: "the pull request cannot be closed",
			setup: func(_ *testing.T, f *mockedGitHub) {
				f.on("PATCH", "/pulls/12", http.StatusInternalServerError, failure)
				f.on("DELETE", "/git/refs/heads/develop", http.StatusNoContent, nil)
			},
			wantMsgs: []string{"github: close pull request #12"},
		},
		{
			name: "neither can be undone",
			setup: func(_ *testing.T, f *mockedGitHub) {
				f.on("PATCH", "/pulls/12", http.StatusInternalServerError, failure)
				f.on("DELETE", "/git/refs/heads/develop", http.StatusInternalServerError, failure)
			},
			wantMsgs: []string{"github: close pull request #12", `github: delete branch "develop"`},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Arrange
			r, f := newRepository(t)
			expectCommit(t, f, "main", changes)
			expectNewRef(t, f, "develop")
			f.on("POST", "/pulls", http.StatusCreated, map[string]any{"number": 12})
			_, err := worktreeHost{r}.Commit(t.Context(), "develop", "main", commitMessage, changes)
			require.NoError(t, err)
			_, err = worktreeHost{r}.OpenMergeRequest(t.Context(), "develop", "main")
			require.NoError(t, err)
			tt.setup(t, f)

			// Act
			err = r.Cleanup(t.Context(), lifecycle.UndoOptions{MergeRequests: true})

			// Assert
			for _, want := range tt.wantMsgs {
				assert.ErrorContains(t, err, want)
			}
		})
	}
}

func expectClosed(t *testing.T, f *mockedGitHub, number int) {
	f.respond("PATCH", fmt.Sprintf("/pulls/%d", number), func(req *http.Request) (*http.Response, error) {
		var body map[string]any
		decode(t, req, &body)
		assert.Equal(t, map[string]any{"state": "closed"}, body)
		return jsonResponse(http.StatusOK, map[string]any{"number": number, "state": "closed"})(req)
	})
}

func TestWorktreeHostFails(t *testing.T) {
	tests := []struct {
		name    string
		setup   func(*mockedGitHub)
		call    func(*testing.T, worktreeHost) error
		wantMsg string
	}{
		{
			name:    "reading a pull request",
			setup:   func(f *mockedGitHub) { f.on("GET", "/pulls/42", http.StatusInternalServerError, failure) },
			call:    func(t *testing.T, h worktreeHost) error { _, err := h.MergeRequest(t.Context(), 42); return err },
			wantMsg: "github: pull request #42",
		},
		{
			name:  "opening a pull request",
			setup: func(f *mockedGitHub) { f.on("POST", "/pulls", http.StatusUnprocessableEntity, failure) },
			call: func(t *testing.T, h worktreeHost) error {
				_, err := h.OpenMergeRequest(t.Context(), "develop", "main")
				return err
			},
			wantMsg: `github: pull request from "develop" into "main"`,
		},
		{
			name:  "reading a file",
			setup: func(f *mockedGitHub) { f.on("GET", "/contents/VERSION", http.StatusNotFound, notFound) },
			call: func(t *testing.T, h worktreeHost) error {
				_, err := h.Read(t.Context(), "VERSION", "develop")
				return err
			},
			wantMsg: `file "VERSION" on "develop"`,
		},
		{
			name:    "reading the branch to commit on",
			setup:   func(f *mockedGitHub) { f.on("GET", "/git/ref/heads/develop", http.StatusInternalServerError, failure) },
			call:    commitOnDevelop,
			wantMsg: `github: branch "develop"`,
		},
		{
			name: "reading its last commit",
			setup: func(f *mockedGitHub) {
				f.on("GET", "/git/ref/heads/develop", http.StatusOK, map[string]any{"object": map[string]any{"sha": parentSHA}})
				f.on("GET", "/git/commits/"+parentSHA, http.StatusInternalServerError, failure)
			},
			call:    commitOnDevelop,
			wantMsg: `github: last commit of "develop"`,
		},
		{
			name: "making the tree",
			setup: func(f *mockedGitHub) {
				expectHead(f, "develop")
				f.on("POST", "/git/trees", http.StatusInternalServerError, failure)
			},
			call:    commitOnDevelop,
			wantMsg: `github: tree on "develop"`,
		},
		{
			name: "making the commit",
			setup: func(f *mockedGitHub) {
				expectHead(f, "develop")
				f.on("POST", "/git/trees", http.StatusCreated, map[string]any{"sha": "tree1"})
				f.on("POST", "/git/commits", http.StatusInternalServerError, failure)
			},
			call:    commitOnDevelop,
			wantMsg: `github: commit to "develop"`,
		},
		{
			name: "creating the branch",
			setup: func(f *mockedGitHub) {
				expectHead(f, "main")
				f.on("POST", "/git/trees", http.StatusCreated, map[string]any{"sha": "tree1"})
				f.on("POST", "/git/commits", http.StatusCreated, map[string]any{"sha": testSHA})
				f.on("POST", "/git/refs", http.StatusUnprocessableEntity, failure)
			},
			call: func(t *testing.T, h worktreeHost) error {
				_, err := h.Commit(t.Context(), "develop", "main", commitMessage, changes)
				return err
			},
			wantMsg: `github: create branch "develop"`,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Arrange
			r, f := newRepository(t)
			tt.setup(f)

			// Act
			err := tt.call(t, worktreeHost{r})

			// Assert
			require.ErrorContains(t, err, tt.wantMsg)
			require.NoError(t, r.Cleanup(t.Context(), lifecycle.UndoOptions{}), "nothing to undo")
		})
	}
}

func expectHead(f *mockedGitHub, branch string) {
	f.on("GET", "/git/ref/heads/"+branch, http.StatusOK, map[string]any{"object": map[string]any{"sha": parentSHA}})
	f.on("GET", "/git/commits/"+parentSHA, http.StatusOK, map[string]any{"sha": parentSHA, "tree": map[string]any{"sha": "tree0"}})
}

func commitOnDevelop(t *testing.T, h worktreeHost) error {
	_, err := h.Commit(t.Context(), "develop", "", commitMessage, changes)
	return err
}
