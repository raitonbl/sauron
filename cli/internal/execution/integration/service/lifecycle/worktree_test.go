package lifecycle

import (
	"context"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"

	"github.com/raitonbl/sauron/plugin-sdk/step"

	"github.com/raitonbl/sauron/cli/internal/execution/integration/service"
)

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
			_, err := w.VersionIsStaged(ctx, service.ManifestEcosystemGo, "", "1.24")
			return err
		}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Arrange
			h := &MockBasedWorktreeHost{}
			h.Test(t)
			t.Cleanup(func() { h.AssertExpectations(t) })
			h.On("RequireProject").Return(errNoProject)
			w := NewWorktree("acme", h, newRepositoryState(t))

			// Act
			err := tt.sentence(t.Context(), w)

			// Assert
			require.ErrorIs(t, err, errNoProject)
		})
	}
}

func TestWorktreeMergeRequestIsOpen(t *testing.T) {
	tests := []struct {
		name    string
		mr      MergeRequest
		setup   func(*Worktree)
		wantErr error
	}{
		{name: "an open merge request", mr: MergeRequest{ID: 42, URL: "https://git/mr/42", SourceBranch: "feature", Open: true}},
		{name: "a merged one", mr: MergeRequest{ID: 42, State: "merged"}, wantErr: errMergeRequestNotOpen},
		{name: "the context already names a branch", mr: MergeRequest{ID: 42, Open: true}, setup: func(w *Worktree) { onBranch(w, "develop") }, wantErr: errBranchNamed},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Arrange
			fx := newWorktree(t)
			if tt.setup != nil {
				tt.setup(fx.worktree)
			}
			fx.host.On("MergeRequest", mock.Anything, int64(42)).Return(tt.mr, nil)
			ctx := t.Context()

			// Act
			got, err := fx.worktree.MergeRequestIsOpen(ctx, 42)

			// Assert
			assert.Equal(t, ctx, got)
			require.ErrorIs(t, err, tt.wantErr)
			ref, ok := lastRecordedGitRef(fx.state)
			if tt.wantErr != nil {
				assert.ErrorContains(t, err, "acme: ")
				assert.Nil(t, fx.worktree.mergeRequest)
				assert.False(t, ok)
				return
			}
			assert.Equal(t, &tt.mr, fx.worktree.mergeRequest)
			assert.Equal(t, step.GitRef{Branch: "feature", MergeRequest: step.MergeRequest{ID: 42, URL: "https://git/mr/42"}}, ref, "the source branch, with no Git event")
		})
	}
}

func TestWorktreeMergeRequestIsOpenPassesTheHostError(t *testing.T) {
	// Arrange
	fx := newWorktree(t)
	fx.host.On("MergeRequest", mock.Anything, int64(42)).Return(nil, errBoom)

	// Act
	_, err := fx.worktree.MergeRequestIsOpen(t.Context(), 42)

	// Assert
	require.ErrorIs(t, err, errBoom)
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
		{name: "the host fails", err: errBoom, wantErr: errBoom},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Arrange
			fx := newWorktree(t)
			fx.host.On("BranchExists", mock.Anything, "develop").Return(tt.exists, tt.err)

			// Act
			_, err := fx.worktree.Branch(t.Context(), "develop")

			// Assert
			require.ErrorIs(t, err, tt.wantErr)
			ref, ok := lastRecordedGitRef(fx.state)
			if tt.wantErr != nil {
				assert.Nil(t, fx.worktree.branch)
				assert.False(t, ok)
				return
			}
			assert.Equal(t, &branch{name: "develop"}, fx.worktree.branch)
			assert.Equal(t, step.GitRef{Branch: "develop"}, ref)
		})
	}
}

func TestWorktreeNewBranch(t *testing.T) {
	// Arrange
	// No host call is expected: a new branch is created lazily.
	fx := newWorktree(t)

	// Act
	_, err := fx.worktree.NewBranch(t.Context(), "sauron/feature", "main")

	// Assert
	require.NoError(t, err)
	assert.Equal(t, &branch{name: "sauron/feature", base: "main"}, fx.worktree.branch)
	_, ok := lastRecordedGitRef(fx.state)
	assert.False(t, ok, "no ref until the branch exists")
	assert.ErrorIs(t, fx.worktree.RequireBranchCreated(), ErrBranchNotCreated)
}

func TestWorktreeNewBranchMatching(t *testing.T) {
	tests := []struct {
		name    string
		glob    string
		wantErr error
	}{
		{name: "a glob", glob: "sauron/*"},
		{name: "no valid branch name", glob: "sauron/*/", wantErr: errInvalidBranch},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Arrange
			fx := newWorktree(t)

			// Act
			_, err := fx.worktree.NewBranchMatching(t.Context(), mustGlob(t, tt.glob), "main")

			// Assert
			require.ErrorIs(t, err, tt.wantErr)
			if tt.wantErr == nil {
				assert.Regexp(t, `^sauron/[a-z0-9]{8}$`, fx.worktree.branch.name)
				assert.Equal(t, "main", fx.worktree.branch.base)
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
			fx := newWorktree(t)
			tt.setup(fx.worktree)

			// Act
			_, errNew := fx.worktree.NewBranch(t.Context(), "x", "main")
			_, errExisting := fx.worktree.Branch(t.Context(), "x")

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
				h.On("Commit", mock.Anything, "develop", "", "test(sauron): a commit", stagedChanges).Return(madeCommit, nil)
			},
			wantRef: step.GitRef{Branch: "develop", SHA: madeCommit.SHA, Event: step.EventPush, At: hostTime},
		},
		{
			name: "to a new branch, created from its base by the commit",
			setup: func(w *Worktree, h *MockBasedWorktreeHost) {
				onNewBranch(w, "sauron/feature", "main")
				h.On("BranchExists", mock.Anything, "sauron/feature").Return(false, nil)
				h.On("Commit", mock.Anything, "sauron/feature", "main", "test(sauron): a commit", stagedChanges).Return(madeCommit, nil)
			},
			wantRef: step.GitRef{Branch: "sauron/feature", SHA: madeCommit.SHA, Event: step.EventPush, At: hostTime},
		},
		{
			name: "to the merge request's source branch",
			setup: func(w *Worktree, h *MockBasedWorktreeHost) {
				onMergeRequest(w, 42, "feature")
				h.On("Commit", mock.Anything, "feature", "", "test(sauron): a commit", stagedChanges).Return(madeCommit, nil)
			},
			wantRef: step.GitRef{Branch: "feature", SHA: madeCommit.SHA, MergeRequest: step.MergeRequest{ID: 42}, Event: step.EventMergeRequest, At: hostTime},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Arrange
			fx := newWorktree(t)
			tt.setup(fx.worktree, fx.host)
			fx.worktree.changes = stagedChanges

			// Act
			_, err := fx.worktree.CommitIsPushed(t.Context())

			// Assert
			require.NoError(t, err)
			ref, _ := lastRecordedGitRef(fx.state)
			assert.Equal(t, tt.wantRef, ref)
			fx.state.AssertCalled(t, "SetCommit", madeCommit.SHA, madeCommit.URL)
			assert.Empty(t, fx.worktree.changes, "the staged changes are sent")
			assert.True(t, fx.worktree.committed)
			assert.NoError(t, fx.worktree.RequireBranchCreated(), "the branch exists once committed to")
		})
	}
}

func TestWorktreeCommitIsPushedRejections(t *testing.T) {
	tests := []struct {
		name    string
		setup   func(*Worktree, *MockBasedWorktreeHost)
		wantErr error
	}{
		{name: "no branch", setup: func(w *Worktree, _ *MockBasedWorktreeHost) { w.changes = stagedChanges }, wantErr: errNoBranch},
		{name: "nothing staged", setup: func(w *Worktree, _ *MockBasedWorktreeHost) { onBranch(w, "develop") }, wantErr: errNoChanges},
		{
			name: "a second commit",
			setup: func(w *Worktree, _ *MockBasedWorktreeHost) {
				onBranch(w, "develop")
				w.changes = stagedChanges
				w.committed = true
			},
			wantErr: errSecondCommit,
		},
		{
			name: "a new branch that already exists",
			setup: func(w *Worktree, h *MockBasedWorktreeHost) {
				onNewBranch(w, "sauron/feature", "main")
				w.changes = stagedChanges
				h.On("BranchExists", mock.Anything, "sauron/feature").Return(true, nil)
			},
			wantErr: errBranchExists,
		},
		{
			name: "the host fails to commit",
			setup: func(w *Worktree, h *MockBasedWorktreeHost) {
				onBranch(w, "develop")
				w.changes = stagedChanges
				h.On("Commit", mock.Anything, "develop", "", "test(sauron): a commit", stagedChanges).Return(nil, errBoom)
			},
			wantErr: errBoom,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Arrange
			fx := newWorktree(t)
			tt.setup(fx.worktree, fx.host)

			// Act
			_, err := fx.worktree.CommitIsPushed(t.Context())

			// Assert
			require.ErrorIs(t, err, tt.wantErr)
			_, ok := lastRecordedGitRef(fx.state)
			assert.False(t, ok, "no Git ref")
		})
	}
}

func TestWorktreeMergeRequestIsOpenedInto(t *testing.T) {
	opened := MergeRequest{ID: 12, URL: "https://git/mr/12", SourceBranch: "develop", Open: true, HeadSHA: madeCommit.SHA, OpenedAt: hostTime.Add(time.Minute)}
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
				w.changes = stagedChanges
				h.On("Commit", mock.Anything, "develop", "", "test(sauron): a commit", stagedChanges).Return(madeCommit, nil).Once()
			},
		},
		{
			name: "from a new branch, created by its commit",
			setup: func(w *Worktree, h *MockBasedWorktreeHost) {
				onNewBranch(w, "develop", "main")
				w.changes = stagedChanges
				h.On("BranchExists", mock.Anything, "develop").Return(false, nil)
				h.On("Commit", mock.Anything, "develop", "main", "test(sauron): a commit", stagedChanges).Return(madeCommit, nil).Once()
			},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Arrange
			fx := newWorktree(t)
			tt.setup(fx.worktree, fx.host)
			fx.host.On("OpenMergeRequest", mock.Anything, "develop", "main").Return(opened, nil)

			// Act
			_, err := fx.worktree.MergeRequestIsOpenedInto(t.Context(), "main")

			// Assert
			require.NoError(t, err)
			assert.Equal(t, &opened, fx.worktree.mergeRequest)
			ref, _ := lastRecordedGitRef(fx.state)
			assert.Equal(t, step.GitRef{Branch: "develop", SHA: madeCommit.SHA, MergeRequest: step.MergeRequest{ID: 12, URL: "https://git/mr/12"}, Event: step.EventMergeRequest, At: opened.OpenedAt}, ref)
		})
	}
}

func TestWorktreeMergeRequestIsOpenedIntoRejections(t *testing.T) {
	tests := []struct {
		name    string
		setup   func(*Worktree, *MockBasedWorktreeHost)
		wantErr error
	}{
		{name: "the context names a merge request", setup: func(w *Worktree, _ *MockBasedWorktreeHost) { onMergeRequest(w, 42, "feature") }, wantErr: errMergeRequestAlreadyNamed},
		{name: "no branch", setup: func(*Worktree, *MockBasedWorktreeHost) {}, wantErr: errNoBranch},
		{name: "a new branch with nothing staged", setup: func(w *Worktree, _ *MockBasedWorktreeHost) { onNewBranch(w, "x", "main") }, wantErr: errNoChanges},
		{
			name: "the host fails to open it",
			setup: func(w *Worktree, h *MockBasedWorktreeHost) {
				onBranch(w, "develop")
				h.On("OpenMergeRequest", mock.Anything, "develop", "main").Return(nil, errBoom)
			},
			wantErr: errBoom,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Arrange
			fx := newWorktree(t)
			tt.setup(fx.worktree, fx.host)

			// Act
			_, err := fx.worktree.MergeRequestIsOpenedInto(t.Context(), "main")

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
