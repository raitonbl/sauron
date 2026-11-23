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

	"github.com/delfimarime/sauron/cli/internal/integration/service/lifecycle"
	"github.com/delfimarime/sauron/plugin-sdk/step"
)

const (
	testSHA   = "4f2a9c1"
	parentSHA = "0ld"
)

var (
	committed = time.Date(2026, 11, 21, 10, 0, 0, 0, time.UTC)
	changes   = []lifecycle.Change{{Path: "VERSION", Content: "1.0.0"}, {Path: "README.md", Content: "hello"}}
)

// expectBranch makes branch exist or not.
func expectBranch(f *fakeGitHub, branch string, exists bool) {
	if exists {
		f.on("GET", "/git/ref/heads/"+branch, http.StatusOK, map[string]any{"object": map[string]any{"sha": parentSHA}})
		return
	}
	f.on("GET", "/git/ref/heads/"+branch, http.StatusNotFound, notFound)
}

// expectCommit answers the commit of want over the last commit of from, made as
// testSHA at committed.
func expectCommit(t *testing.T, f *fakeGitHub, from string, want []lifecycle.Change) {
	f.on("GET", "/git/ref/heads/"+from, http.StatusOK, map[string]any{"object": map[string]any{"sha": parentSHA}})
	f.on("GET", "/git/commits/"+parentSHA, http.StatusOK, map[string]any{"sha": parentSHA, "tree": map[string]any{"sha": "tree0"}})
	f.handle("POST", "/git/trees", func(w http.ResponseWriter, r *http.Request) {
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
		reply(w, http.StatusCreated, map[string]any{"sha": "tree1"})
	})
	f.handle("POST", "/git/commits", func(w http.ResponseWriter, r *http.Request) {
		var body struct {
			Message string   `json:"message"`
			Tree    string   `json:"tree"`
			Parents []string `json:"parents"`
		}
		decode(t, r, &body)
		assert.Equal(t, lifecycle.CommitMessage, body.Message)
		assert.Equal(t, "tree1", body.Tree)
		assert.Equal(t, []string{parentSHA}, body.Parents)
		reply(w, http.StatusCreated, map[string]any{"sha": testSHA, "committer": map[string]any{"date": committed}})
	})
}

// expectPush expects branch to move to testSHA.
func expectPush(t *testing.T, f *fakeGitHub, branch string) {
	f.handle("PATCH", "/git/refs/heads/"+branch, func(w http.ResponseWriter, r *http.Request) {
		var body gh.UpdateRef
		decode(t, r, &body)
		assert.Equal(t, testSHA, body.SHA)
		assert.Nil(t, body.Force, "a branch only moves forward")
		reply(w, http.StatusOK, map[string]any{"ref": "refs/heads/" + branch})
	})
}

// expectNewRef expects branch to be created at testSHA.
func expectNewRef(t *testing.T, f *fakeGitHub, branch string) {
	f.handle("POST", "/git/refs", func(w http.ResponseWriter, r *http.Request) {
		var body gh.CreateRef
		decode(t, r, &body)
		assert.Equal(t, gh.CreateRef{Ref: "refs/heads/" + branch, SHA: testSHA}, body)
		reply(w, http.StatusCreated, map[string]any{"ref": body.Ref})
	})
}

func TestHostRequire(t *testing.T) {
	tests := []struct {
		name    string
		project bool
		wantErr error
	}{
		{name: "the project is named", project: true},
		{name: "no project yet", wantErr: ErrNoProject},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Arrange
			r, _ := newRepository(t)
			if !tt.project {
				r.state.project = nil
			}

			// Act
			err := host{r}.Require()

			// Assert
			require.ErrorIs(t, err, tt.wantErr)
		})
	}
}

func TestHostBranchExists(t *testing.T) {
	tests := []struct {
		name    string
		status  int
		want    bool
		wantErr bool
	}{
		{name: "it exists", status: http.StatusOK, want: true},
		{name: "it does not", status: http.StatusNotFound},
		{name: "GitHub fails", status: http.StatusInternalServerError, wantErr: true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Arrange
			r, f := newRepository(t)
			f.on("GET", "/git/ref/heads/develop", tt.status, map[string]any{"object": map[string]any{"sha": parentSHA}})

			// Act
			got, err := host{r}.BranchExists(t.Context(), "develop")

			// Assert
			if tt.wantErr {
				require.ErrorContains(t, err, `github: branch "develop"`)
				return
			}
			require.NoError(t, err)
			assert.Equal(t, tt.want, got)
		})
	}
}

func TestHostMergeRequest(t *testing.T) {
	opened := committed.Add(-time.Hour)
	tests := []struct {
		name  string
		state string
		want  lifecycle.MergeRequest
	}{
		{name: "an open pull request", state: "open", want: lifecycle.MergeRequest{ID: 42, SourceBranch: "feature", Open: true, State: "open", SHA: testSHA, At: opened}},
		{name: "a closed one", state: "closed", want: lifecycle.MergeRequest{ID: 42, SourceBranch: "feature", State: "closed", SHA: testSHA, At: opened}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Arrange
			r, f := newRepository(t)
			f.on("GET", "/pulls/42", http.StatusOK, map[string]any{"number": 42, "state": tt.state, "created_at": opened, "head": map[string]any{"ref": "feature", "sha": testSHA}})

			// Act
			got, err := host{r}.MergeRequest(t.Context(), 42)

			// Assert
			require.NoError(t, err)
			assert.Equal(t, tt.want, got)
		})
	}
}

func TestHostOpenMergeRequest(t *testing.T) {
	// Arrange
	r, f := newRepository(t)
	f.handle("POST", "/pulls", func(w http.ResponseWriter, req *http.Request) {
		var body gh.CreatePullRequest
		decode(t, req, &body)
		assert.Equal(t, gh.CreatePullRequest{Title: new("Sauron: develop into main"), Head: "develop", Base: "main"}, body)
		reply(w, http.StatusCreated, map[string]any{"number": 12, "state": "open", "created_at": committed, "head": map[string]any{"ref": "develop", "sha": testSHA}})
	})

	// Act
	got, err := host{r}.OpenMergeRequest(t.Context(), "develop", "main")

	// Assert
	require.NoError(t, err)
	assert.Equal(t, lifecycle.MergeRequest{ID: 12, SourceBranch: "develop", Open: true, State: "open", SHA: testSHA, At: committed}, got)
	expectClosed(t, f, 12)
	require.NoError(t, r.Cleanup(t.Context(), lifecycle.UndoOptions{MergeRequests: true}), "cleanup closes the pull request")
}

func TestHostRead(t *testing.T) {
	tests := []struct {
		name     string
		status   int
		body     any
		want     lifecycle.File
		wantErr  error
		wantFail bool
	}{
		{
			name: "a file",
			body: map[string]any{"type": "file", "path": "VERSION", "encoding": "base64", "content": base64.StdEncoding.EncodeToString([]byte("1.0.0"))},
			want: lifecycle.File{Exists: true, Content: "1.0.0"},
		},
		{name: "a directory", body: []map[string]any{{"type": "file", "path": "VERSION/a"}}, wantErr: lifecycle.ErrNotAFile, wantFail: true},
		{name: "a file that does not exist", status: http.StatusNotFound, body: map[string]any{"message": "Not Found"}, wantErr: lifecycle.ErrFileNotFound},
		{name: "a server error", status: http.StatusBadGateway, body: map[string]any{"message": "bad gateway"}, wantFail: true},
		{
			name:     "a file too large for its content to come with it",
			body:     map[string]any{"type": "file", "path": "VERSION", "encoding": "none", "content": ""},
			wantFail: true,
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
			f.handle("GET", "/contents/VERSION", func(w http.ResponseWriter, req *http.Request) {
				assert.Equal(t, "develop", req.URL.Query().Get("ref"))
				reply(w, status, tt.body)
			})

			// Act
			got, err := host{r}.Read(t.Context(), "VERSION", "develop")

			// Assert
			switch {
			case tt.wantFail:
				require.Error(t, err)
				assert.NotErrorIs(t, err, lifecycle.ErrFileNotFound)
			case tt.wantErr != nil:
				require.ErrorIs(t, err, tt.wantErr)
			default:
				require.NoError(t, err)
			}
			assert.Equal(t, tt.want, got)
		})
	}
}

func TestHostCommit(t *testing.T) {
	tests := []struct {
		name     string
		start    string
		setup    func(*testing.T, *fakeGitHub)
		wantUndo func(*fakeGitHub)
	}{
		{
			name: "on an existing branch, moved forward, which cleanup leaves alone",
			setup: func(t *testing.T, f *fakeGitHub) {
				expectCommit(t, f, "develop", changes)
				expectPush(t, f, "develop")
			},
			wantUndo: func(*fakeGitHub) {},
		},
		{
			name:  "creating the branch over its start, which cleanup deletes",
			start: "main",
			setup: func(t *testing.T, f *fakeGitHub) {
				expectCommit(t, f, "main", changes)
				expectNewRef(t, f, "develop")
			},
			wantUndo: func(f *fakeGitHub) { f.on("DELETE", "/git/refs/heads/develop", http.StatusNoContent, nil) },
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Arrange
			r, f := newRepository(t)
			tt.setup(t, f)

			// Act
			got, err := host{r}.Commit(t.Context(), "develop", tt.start, changes)

			// Assert
			require.NoError(t, err)
			assert.Equal(t, lifecycle.Commit{SHA: testSHA, At: committed}, got)
			tt.wantUndo(f)
			require.NoError(t, r.Cleanup(t.Context(), lifecycle.UndoOptions{}))
		})
	}
}

func TestHostCommitRejectedWhenTheBranchMoved(t *testing.T) {
	// Arrange
	r, f := newRepository(t)
	expectCommit(t, f, "develop", changes)
	f.on("PATCH", "/git/refs/heads/develop", http.StatusUnprocessableEntity, map[string]any{"message": "Update is not a fast forward"})

	// Act
	_, err := host{r}.Commit(t.Context(), "develop", "", changes)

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
			f.handle("PATCH", "/pulls/12", func(w http.ResponseWriter, _ *http.Request) {
				closed++
				reply(w, http.StatusOK, map[string]any{"number": 12, "state": "closed"})
			})
			f.handle("DELETE", "/git/refs/heads/develop", func(w http.ResponseWriter, _ *http.Request) {
				deleted++
				reply(w, http.StatusNoContent, nil)
			})
			_, err := host{r}.Commit(t.Context(), "develop", "main", changes)
			require.NoError(t, err)
			_, err = host{r}.OpenMergeRequest(t.Context(), "develop", "main")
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
		name    string
		setup   func(*testing.T, *fakeGitHub)
		wantErr []string
	}{
		{
			name: "the pull request cannot be closed",
			setup: func(_ *testing.T, f *fakeGitHub) {
				f.on("PATCH", "/pulls/12", http.StatusInternalServerError, failure)
				f.on("DELETE", "/git/refs/heads/develop", http.StatusNoContent, nil)
			},
			wantErr: []string{"github: close pull request #12"},
		},
		{
			name: "neither can be undone",
			setup: func(_ *testing.T, f *fakeGitHub) {
				f.on("PATCH", "/pulls/12", http.StatusInternalServerError, failure)
				f.on("DELETE", "/git/refs/heads/develop", http.StatusInternalServerError, failure)
			},
			wantErr: []string{"github: close pull request #12", `github: delete branch "develop"`},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Arrange
			r, f := newRepository(t)
			expectCommit(t, f, "main", changes)
			expectNewRef(t, f, "develop")
			f.on("POST", "/pulls", http.StatusCreated, map[string]any{"number": 12})
			_, err := host{r}.Commit(t.Context(), "develop", "main", changes)
			require.NoError(t, err)
			_, err = host{r}.OpenMergeRequest(t.Context(), "develop", "main")
			require.NoError(t, err)
			tt.setup(t, f)

			// Act
			err = r.Cleanup(t.Context(), lifecycle.UndoOptions{MergeRequests: true})

			// Assert
			for _, want := range tt.wantErr {
				assert.ErrorContains(t, err, want)
			}
		})
	}
}

// expectClosed answers the close of pull request number.
func expectClosed(t *testing.T, f *fakeGitHub, number int) {
	f.handle("PATCH", fmt.Sprintf("/pulls/%d", number), func(w http.ResponseWriter, req *http.Request) {
		var body map[string]any
		decode(t, req, &body)
		assert.Equal(t, map[string]any{"state": "closed"}, body)
		reply(w, http.StatusOK, map[string]any{"number": number, "state": "closed"})
	})
}

// failure is GitHub's answer to a call that fails.
var failure = map[string]any{"message": "Server Error"}

func TestHostFails(t *testing.T) {
	tests := []struct {
		name    string
		setup   func(*fakeGitHub)
		call    func(*testing.T, host) error
		wantErr string
	}{
		{
			name:    "reading a pull request",
			setup:   func(f *fakeGitHub) { f.on("GET", "/pulls/42", http.StatusInternalServerError, failure) },
			call:    func(t *testing.T, h host) error { _, err := h.MergeRequest(t.Context(), 42); return err },
			wantErr: "github: pull request #42",
		},
		{
			name:  "opening a pull request",
			setup: func(f *fakeGitHub) { f.on("POST", "/pulls", http.StatusUnprocessableEntity, failure) },
			call: func(t *testing.T, h host) error {
				_, err := h.OpenMergeRequest(t.Context(), "develop", "main")
				return err
			},
			wantErr: `github: pull request from "develop" into "main"`,
		},
		{
			name:    "reading a file",
			setup:   func(f *fakeGitHub) { f.on("GET", "/contents/VERSION", http.StatusNotFound, notFound) },
			call:    func(t *testing.T, h host) error { _, err := h.Read(t.Context(), "VERSION", "develop"); return err },
			wantErr: `file "VERSION" on "develop"`,
		},
		{
			name:    "reading the branch to commit on",
			setup:   func(f *fakeGitHub) { f.on("GET", "/git/ref/heads/develop", http.StatusInternalServerError, failure) },
			call:    commitOnDevelop,
			wantErr: `github: branch "develop"`,
		},
		{
			name: "reading its last commit",
			setup: func(f *fakeGitHub) {
				f.on("GET", "/git/ref/heads/develop", http.StatusOK, map[string]any{"object": map[string]any{"sha": parentSHA}})
				f.on("GET", "/git/commits/"+parentSHA, http.StatusInternalServerError, failure)
			},
			call:    commitOnDevelop,
			wantErr: `github: last commit of "develop"`,
		},
		{
			name: "making the tree",
			setup: func(f *fakeGitHub) {
				expectHead(f, "develop")
				f.on("POST", "/git/trees", http.StatusInternalServerError, failure)
			},
			call:    commitOnDevelop,
			wantErr: `github: tree on "develop"`,
		},
		{
			name: "making the commit",
			setup: func(f *fakeGitHub) {
				expectHead(f, "develop")
				f.on("POST", "/git/trees", http.StatusCreated, map[string]any{"sha": "tree1"})
				f.on("POST", "/git/commits", http.StatusInternalServerError, failure)
			},
			call:    commitOnDevelop,
			wantErr: `github: commit to "develop"`,
		},
		{
			name: "creating the branch",
			setup: func(f *fakeGitHub) {
				expectHead(f, "main")
				f.on("POST", "/git/trees", http.StatusCreated, map[string]any{"sha": "tree1"})
				f.on("POST", "/git/commits", http.StatusCreated, map[string]any{"sha": testSHA})
				f.on("POST", "/git/refs", http.StatusUnprocessableEntity, failure)
			},
			call: func(t *testing.T, h host) error {
				_, err := h.Commit(t.Context(), "develop", "main", changes)
				return err
			},
			wantErr: `github: create branch "develop"`,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Arrange
			r, f := newRepository(t)
			tt.setup(f)

			// Act
			err := tt.call(t, host{r})

			// Assert
			require.ErrorContains(t, err, tt.wantErr)
			require.NoError(t, r.Cleanup(t.Context(), lifecycle.UndoOptions{}), "nothing to undo")
		})
	}
}

// expectHead answers the last commit of branch, parentSHA over tree0.
func expectHead(f *fakeGitHub, branch string) {
	f.on("GET", "/git/ref/heads/"+branch, http.StatusOK, map[string]any{"object": map[string]any{"sha": parentSHA}})
	f.on("GET", "/git/commits/"+parentSHA, http.StatusOK, map[string]any{"sha": parentSHA, "tree": map[string]any{"sha": "tree0"}})
}

// commitOnDevelop commits changes on the existing branch develop.
func commitOnDevelop(t *testing.T, h host) error {
	_, err := h.Commit(t.Context(), "develop", "", changes)
	return err
}
