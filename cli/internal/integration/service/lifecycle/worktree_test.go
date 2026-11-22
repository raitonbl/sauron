package lifecycle

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"

	"github.com/delfimarime/sauron/cli/internal/integration/service"
	servicemock "github.com/delfimarime/sauron/cli/internal/integration/service/mock"
	"github.com/delfimarime/sauron/plugin-sdk/step"
)

var (
	errNoProject = errors.New("acme: no project")
	errHost      = errors.New("acme: the host failed")
	at           = time.Date(2026, 11, 21, 10, 0, 0, 0, time.UTC)
	made         = Commit{SHA: "4f2a9c1", At: at}
	staged       = []Change{{Path: "VERSION", Content: "1.0.0"}}
)

// newWorktree returns the Worktree of a scenario that named its project, on a host
// mock that expects only what each test sets.
func newWorktree(t *testing.T) (*Worktree, *MockBasedWorktreeHost) {
	h := &MockBasedWorktreeHost{}
	h.Test(t)
	t.Cleanup(func() { h.AssertExpectations(t) })
	h.On("Require").Return(nil).Maybe()
	return NewWorktree(h, newRepositoryState(t), WorktreeConfig{Prefix: "acme"}), h
}

// newRepositoryState returns the State of a scenario that takes any Git ref.
func newRepositoryState(t *testing.T) *servicemock.MockBasedRepositoryState {
	s := &servicemock.MockBasedRepositoryState{}
	s.Test(t)
	s.On("WithGitRef", mock.Anything).Return(nil).Maybe()
	return s
}

// recorded returns the last Git ref the worktree recorded, and whether it recorded one.
func recorded(t *testing.T, w *Worktree) (step.GitRef, bool) {
	t.Helper()
	s, ok := w.shared.(*servicemock.MockBasedRepositoryState)
	require.True(t, ok)
	var ref step.GitRef
	found := false
	for _, c := range s.Calls {
		if c.Method == "WithGitRef" {
			ref, found = c.Arguments.Get(0).(step.GitRef), true //nolint:forcetypeassert // WithGitRef's argument
		}
	}
	return ref, found
}

// onBranch makes w work on the existing branch name.
func onBranch(w *Worktree, name string) {
	w.branch = &branch{name: name}
}

// onNewBranch makes w work on the new branch name, based on base.
func onNewBranch(w *Worktree, name, base string) {
	w.branch = &branch{name: name, base: base}
}

// onMergeRequest makes w work on the open merge request id, from source.
func onMergeRequest(w *Worktree, id int64, source string) {
	w.mergeRequest = &MergeRequest{ID: id, SourceBranch: source, Open: true}
}

func TestWorktreeRequiresTheProject(t *testing.T) {
	tests := []struct {
		name     string
		sentence func(context.Context, *Worktree) error
	}{
		{"the merge request", func(ctx context.Context, w *Worktree) error { _, err := w.MergeRequestIsOpen(ctx, 1); return err }},
		{"a branch", func(ctx context.Context, w *Worktree) error { _, err := w.Branch(ctx, "x"); return err }},
		{"a new branch", func(ctx context.Context, w *Worktree) error { _, err := w.NewBranch(ctx, "x", "main"); return err }},
		{"a commit", func(ctx context.Context, w *Worktree) error { _, err := w.CommitIsPushed(ctx); return err }},
		{"a merge request", func(ctx context.Context, w *Worktree) error {
			_, err := w.MergeRequestIsOpenedInto(ctx, "main")
			return err
		}},
		{"a file", func(ctx context.Context, w *Worktree) error {
			_, err := w.FileIsStagedWith(ctx, "a", step.DocString{Content: "1"})
			return err
		}},
		{"a version", func(ctx context.Context, w *Worktree) error {
			_, err := w.VersionIsStaged(ctx, service.EcosystemGo, "", "1.24")
			return err
		}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Arrange
			h := &MockBasedWorktreeHost{}
			h.Test(t)
			h.On("Require").Return(errNoProject)
			w := NewWorktree(h, newRepositoryState(t), WorktreeConfig{Prefix: "acme"})

			// Act
			err := tt.sentence(t.Context(), w)

			// Assert
			require.ErrorIs(t, err, errNoProject)
			h.AssertExpectations(t)
		})
	}
}

func TestWorktreeMergeRequestIsOpen(t *testing.T) {
	tests := []struct {
		name    string
		mr      MergeRequest
		branch  bool
		wantErr error
	}{
		{name: "an open merge request", mr: MergeRequest{ID: 42, URL: "https://git/mr/42", SourceBranch: "feature", Open: true}},
		{name: "a merged one", mr: MergeRequest{ID: 42, State: "merged"}, wantErr: errMergeRequestNotOpen},
		{name: "the context already names a branch", mr: MergeRequest{ID: 42, Open: true}, branch: true, wantErr: errBranchNamed},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Arrange
			w, h := newWorktree(t)
			if tt.branch {
				onBranch(w, "develop")
			}
			h.On("MergeRequest", mock.Anything, int64(42)).Return(tt.mr, nil)
			ctx := t.Context()

			// Act
			got, err := w.MergeRequestIsOpen(ctx, 42)

			// Assert
			assert.Equal(t, ctx, got)
			require.ErrorIs(t, err, tt.wantErr)
			ref, ok := recorded(t, w)
			if tt.wantErr != nil {
				assert.ErrorContains(t, err, "acme: ")
				assert.Nil(t, w.mergeRequest)
				assert.False(t, ok)
				return
			}
			assert.Equal(t, &tt.mr, w.mergeRequest)
			assert.Equal(t, step.GitRef{Branch: "feature", MergeRequest: step.MergeRequest{ID: 42, URL: "https://git/mr/42"}}, ref, "the source branch, with no Git event")
		})
	}
}

func TestWorktreeMergeRequestIsOpenPassesTheHostError(t *testing.T) {
	// Arrange
	w, h := newWorktree(t)
	h.On("MergeRequest", mock.Anything, int64(42)).Return(nil, errHost)

	// Act
	_, err := w.MergeRequestIsOpen(t.Context(), 42)

	// Assert
	require.ErrorIs(t, err, errHost)
}

func TestWorktreeBranch(t *testing.T) {
	tests := []struct {
		name    string
		exists  bool
		err     error
		wantErr error
	}{
		{name: "an existing branch", exists: true},
		{name: "a branch that does not exist", wantErr: errBranchMissing},
		{name: "the host fails", err: errHost, wantErr: errHost},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Arrange
			w, h := newWorktree(t)
			h.On("BranchExists", mock.Anything, "develop").Return(tt.exists, tt.err)

			// Act
			_, err := w.Branch(t.Context(), "develop")

			// Assert
			require.ErrorIs(t, err, tt.wantErr)
			ref, ok := recorded(t, w)
			if tt.wantErr != nil {
				assert.Nil(t, w.branch)
				assert.False(t, ok)
				return
			}
			assert.Equal(t, &branch{name: "develop"}, w.branch)
			assert.Equal(t, step.GitRef{Branch: "develop"}, ref)
		})
	}
}

func TestWorktreeNewBranch(t *testing.T) {
	// Arrange
	// No host call is expected: a new branch is created lazily.
	w, _ := newWorktree(t)

	// Act
	_, err := w.NewBranch(t.Context(), "sauron/feature", "main")

	// Assert
	require.NoError(t, err)
	assert.Equal(t, &branch{name: "sauron/feature", base: "main"}, w.branch)
	_, ok := recorded(t, w)
	assert.False(t, ok, "no ref until the branch exists")
	assert.ErrorIs(t, w.RequireBranchCreated(), ErrBranchNotCreated)
}

func TestWorktreeNewBranchMatching(t *testing.T) {
	tests := []struct {
		name    string
		glob    string
		wantErr error
	}{
		{name: "a glob", glob: "sauron/*"},
		{name: "no valid branch name", glob: "sauron/*/", wantErr: ErrInvalidBranch},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Arrange
			w, _ := newWorktree(t)

			// Act
			_, err := w.NewBranchMatching(t.Context(), mustGlob(t, tt.glob), "main")

			// Assert
			require.ErrorIs(t, err, tt.wantErr)
			if tt.wantErr == nil {
				assert.Regexp(t, `^sauron/[a-z0-9]{8}$`, w.branch.name)
				assert.Equal(t, "main", w.branch.base)
			}
		})
	}
}

func TestWorktreeBranchIsNamedOnce(t *testing.T) {
	tests := []struct {
		name  string
		setup func(*Worktree)
	}{
		{"after a branch", func(w *Worktree) { onBranch(w, "develop") }},
		{"after a merge request", func(w *Worktree) { onMergeRequest(w, 42, "feature") }},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Arrange
			w, _ := newWorktree(t)
			tt.setup(w)

			// Act
			_, errNew := w.NewBranch(t.Context(), "x", "main")
			_, errExisting := w.Branch(t.Context(), "x")

			// Assert
			require.ErrorIs(t, errNew, errBranchNamed)
			require.ErrorIs(t, errExisting, errBranchNamed)
		})
	}
}

func TestWorktreeCommitIsPushed(t *testing.T) {
	tests := []struct {
		name    string
		setup   func(*Worktree, *MockBasedWorktreeHost)
		wantRef step.GitRef
	}{
		{
			name: "to an existing branch",
			setup: func(w *Worktree, h *MockBasedWorktreeHost) {
				onBranch(w, "develop")
				h.On("Commit", mock.Anything, "develop", "", staged).Return(made, nil)
			},
			wantRef: step.GitRef{Branch: "develop", SHA: made.SHA, Event: step.EventPush, At: at},
		},
		{
			name: "to a new branch, created from its base by the commit",
			setup: func(w *Worktree, h *MockBasedWorktreeHost) {
				onNewBranch(w, "sauron/feature", "main")
				h.On("BranchExists", mock.Anything, "sauron/feature").Return(false, nil)
				h.On("Commit", mock.Anything, "sauron/feature", "main", staged).Return(made, nil)
			},
			wantRef: step.GitRef{Branch: "sauron/feature", SHA: made.SHA, Event: step.EventPush, At: at},
		},
		{
			name: "to the merge request's source branch",
			setup: func(w *Worktree, h *MockBasedWorktreeHost) {
				onMergeRequest(w, 42, "feature")
				h.On("Commit", mock.Anything, "feature", "", staged).Return(made, nil)
			},
			wantRef: step.GitRef{Branch: "feature", SHA: made.SHA, MergeRequest: step.MergeRequest{ID: 42}, Event: step.EventMergeRequest, At: at},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Arrange
			w, h := newWorktree(t)
			tt.setup(w, h)
			w.changes = staged

			// Act
			_, err := w.CommitIsPushed(t.Context())

			// Assert
			require.NoError(t, err)
			ref, _ := recorded(t, w)
			assert.Equal(t, tt.wantRef, ref)
			assert.Empty(t, w.changes, "the staged changes are sent")
			assert.True(t, w.committed)
			assert.NoError(t, w.RequireBranchCreated(), "the branch exists once committed to")
		})
	}
}

func TestWorktreeCommitIsPushedRejections(t *testing.T) {
	tests := []struct {
		name    string
		setup   func(*Worktree, *MockBasedWorktreeHost)
		wantErr error
	}{
		{name: "no branch", setup: func(w *Worktree, _ *MockBasedWorktreeHost) { w.changes = staged }, wantErr: ErrNoBranch},
		{name: "nothing staged", setup: func(w *Worktree, _ *MockBasedWorktreeHost) { onBranch(w, "develop") }, wantErr: errNoChanges},
		{
			name: "a second commit",
			setup: func(w *Worktree, _ *MockBasedWorktreeHost) {
				onBranch(w, "develop")
				w.changes = staged
				w.committed = true
			},
			wantErr: errSecondCommit,
		},
		{
			name: "a new branch that already exists",
			setup: func(w *Worktree, h *MockBasedWorktreeHost) {
				onNewBranch(w, "sauron/feature", "main")
				w.changes = staged
				h.On("BranchExists", mock.Anything, "sauron/feature").Return(true, nil)
			},
			wantErr: errBranchExists,
		},
		{
			name: "the host fails to commit",
			setup: func(w *Worktree, h *MockBasedWorktreeHost) {
				onBranch(w, "develop")
				w.changes = staged
				h.On("Commit", mock.Anything, "develop", "", staged).Return(nil, errHost)
			},
			wantErr: errHost,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Arrange
			w, h := newWorktree(t)
			tt.setup(w, h)

			// Act
			_, err := w.CommitIsPushed(t.Context())

			// Assert
			require.ErrorIs(t, err, tt.wantErr)
			_, ok := recorded(t, w)
			assert.False(t, ok, "no Git ref")
		})
	}
}

func TestWorktreeMergeRequestIsOpenedInto(t *testing.T) {
	opened := MergeRequest{ID: 12, URL: "https://git/mr/12", SourceBranch: "develop", Open: true, SHA: made.SHA, At: at.Add(time.Minute)}
	tests := []struct {
		name  string
		setup func(*Worktree, *MockBasedWorktreeHost)
	}{
		{
			name:  "from an existing branch, in place",
			setup: func(w *Worktree, _ *MockBasedWorktreeHost) { onBranch(w, "develop") },
		},
		{
			name: "from an existing branch, after committing what is staged",
			setup: func(w *Worktree, h *MockBasedWorktreeHost) {
				onBranch(w, "develop")
				w.changes = staged
				h.On("Commit", mock.Anything, "develop", "", staged).Return(made, nil).Once()
			},
		},
		{
			name: "from a new branch, created by its commit",
			setup: func(w *Worktree, h *MockBasedWorktreeHost) {
				onNewBranch(w, "develop", "main")
				w.changes = staged
				h.On("BranchExists", mock.Anything, "develop").Return(false, nil)
				h.On("Commit", mock.Anything, "develop", "main", staged).Return(made, nil).Once()
			},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Arrange
			w, h := newWorktree(t)
			tt.setup(w, h)
			h.On("OpenMergeRequest", mock.Anything, "develop", "main").Return(opened, nil)

			// Act
			_, err := w.MergeRequestIsOpenedInto(t.Context(), "main")

			// Assert
			require.NoError(t, err)
			assert.Equal(t, &opened, w.mergeRequest)
			ref, _ := recorded(t, w)
			assert.Equal(t, step.GitRef{Branch: "develop", SHA: made.SHA, MergeRequest: step.MergeRequest{ID: 12, URL: "https://git/mr/12"}, Event: step.EventMergeRequest, At: opened.At}, ref)
		})
	}
}

func TestWorktreeMergeRequestIsOpenedIntoRejections(t *testing.T) {
	tests := []struct {
		name    string
		setup   func(*Worktree, *MockBasedWorktreeHost)
		wantErr error
	}{
		{name: "the context names a merge request", setup: func(w *Worktree, _ *MockBasedWorktreeHost) { onMergeRequest(w, 42, "feature") }, wantErr: errMergeRequestExists},
		{name: "no branch", setup: func(*Worktree, *MockBasedWorktreeHost) {}, wantErr: ErrNoBranch},
		{name: "a new branch with nothing staged", setup: func(w *Worktree, _ *MockBasedWorktreeHost) { onNewBranch(w, "x", "main") }, wantErr: errNoChanges},
		{
			name: "the host fails to open it",
			setup: func(w *Worktree, h *MockBasedWorktreeHost) {
				onBranch(w, "develop")
				h.On("OpenMergeRequest", mock.Anything, "develop", "main").Return(nil, errHost)
			},
			wantErr: errHost,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Arrange
			w, h := newWorktree(t)
			tt.setup(w, h)

			// Act
			_, err := w.MergeRequestIsOpenedInto(t.Context(), "main")

			// Assert
			require.ErrorIs(t, err, tt.wantErr)
		})
	}
}

func TestMergeRequestTitle(t *testing.T) {
	tests := []struct {
		name           string
		source, target string
		want           string
	}{
		{name: "a feature branch into main", source: "develop", target: "main", want: "Sauron: develop into main"},
		{name: "a nested branch name", source: "feature/x", target: "release/1.0", want: "Sauron: feature/x into release/1.0"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Act
			got := MergeRequestTitle(tt.source, tt.target)

			// Assert
			assert.Equal(t, tt.want, got)
		})
	}
}
