package gitlab

import (
	"encoding/base64"
	"errors"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"
	gl "gitlab.com/gitlab-org/api/client-go"

	"github.com/raitonbl/sauron/plugin-sdk/step"

	"github.com/raitonbl/sauron/cli/internal/execution/integration/service/lifecycle"
)

const lastCommit = "c0ffee"

var created = time.Date(2026, 11, 20, 10, 0, 0, 0, time.UTC)

func TestWorktreeHostBranchExists(t *testing.T) {
	tests := []struct {
		name    string
		err     error
		want    bool
		wantErr error
	}{
		{name: "it exists", want: true},
		{name: "it does not", err: gl.ErrNotFound},
		{name: "GitLab fails", err: errBoom, wantErr: errBoom},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Arrange
			r, tc := newRepository(t)
			tc.branches.On("GetBranch", testProject.ID, "develop", mock.Anything).Return(&gl.Branch{Name: "develop"}, &gl.Response{}, tt.err).Once()

			// Act
			got, err := worktreeHost{r}.BranchExists(t.Context(), "develop")

			// Assert
			require.ErrorIs(t, err, tt.wantErr)
			assert.Equal(t, tt.want, got)
		})
	}
}

func TestWorktreeHostMergeRequest(t *testing.T) {
	tests := []struct {
		name  string
		state string
		want  lifecycle.MergeRequest
	}{
		{name: "an open merge request", state: "opened", want: lifecycle.MergeRequest{ID: 42, SourceBranch: "feature", Open: true, State: "opened", HeadSHA: testSHA, OpenedAt: created}},
		{name: "a merged one", state: "merged", want: lifecycle.MergeRequest{ID: 42, SourceBranch: "feature", State: "merged", HeadSHA: testSHA, OpenedAt: created}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Arrange
			r, tc := newRepository(t)
			tc.mergeRequests.On("GetMergeRequest", testProject.ID, int64(42), (*gl.GetMergeRequestsOptions)(nil), mock.Anything).
				Return(&gl.MergeRequest{IID: 42, SourceBranch: "feature", State: tt.state, SHA: testSHA, CreatedAt: &created}, &gl.Response{}, nil).Once()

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
	r, tc := newRepository(t)
	tc.mergeRequests.On("CreateMergeRequest", testProject.ID, &gl.CreateMergeRequestOptions{
		Title:        new("Sauron: develop into main"),
		SourceBranch: new("develop"),
		TargetBranch: new("main"),
	}, mock.Anything).
		Return(&gl.MergeRequest{IID: 12, SourceBranch: "develop", State: "opened", SHA: testSHA, CreatedAt: &created}, &gl.Response{}, nil).Once()

	// Act
	got, err := worktreeHost{r}.OpenMergeRequest(t.Context(), "develop", "main")

	// Assert
	require.NoError(t, err)
	assert.Equal(t, lifecycle.MergeRequest{ID: 12, SourceBranch: "develop", Open: true, State: "opened", HeadSHA: testSHA, OpenedAt: created}, got)
	tc.mergeRequests.On("UpdateMergeRequest", testProject.ID, int64(12), &gl.UpdateMergeRequestOptions{StateEvent: new("close")}, mock.Anything).
		Return(&gl.MergeRequest{}, &gl.Response{}, nil).Once()
	require.NoError(t, r.Cleanup(t.Context(), lifecycle.UndoOptions{MergeRequests: true}), "cleanup closes the merge request")
}

func TestWorktreeHostRead(t *testing.T) {
	tests := []struct {
		name     string
		encoding string
		content  string
	}{
		{name: "a base64 file", encoding: "base64", content: base64.StdEncoding.EncodeToString([]byte("1.0.0"))},
		{name: "a plain file", content: "1.0.0"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Arrange
			r, tc := newRepository(t)
			tc.repositoryFiles.On("GetFile", testProject.ID, "VERSION", &gl.GetFileOptions{Ref: new("develop")}, mock.Anything).
				Return(&gl.File{Encoding: tt.encoding, Content: tt.content, LastCommitID: lastCommit}, &gl.Response{}, nil).Once()

			// Act
			got, err := worktreeHost{r}.Read(t.Context(), "VERSION", "develop")

			// Assert
			require.NoError(t, err)
			assert.Equal(t, lifecycle.File{Exists: true, Content: "1.0.0", Version: lastCommit}, got)
		})
	}
}

func TestWorktreeHostReadFailures(t *testing.T) {
	tests := []struct {
		name    string
		err     error
		wantErr error
	}{
		{name: "a file that does not exist", err: gl.ErrNotFound, wantErr: lifecycle.ErrFileNotFound},
		{name: "a server error", err: errBoom, wantErr: errBoom},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Arrange
			r, tc := newRepository(t)
			tc.repositoryFiles.On("GetFile", testProject.ID, "VERSION", mock.Anything, mock.Anything).
				Return(nil, &gl.Response{}, tt.err).Once()

			// Act
			_, err := worktreeHost{r}.Read(t.Context(), "VERSION", "develop")

			// Assert
			require.ErrorIs(t, err, tt.wantErr)
			assert.Equal(t, errors.Is(tt.err, gl.ErrNotFound), errors.Is(err, lifecycle.ErrFileNotFound))
		})
	}
}

func TestWorktreeHostReadRejectsBadBase64(t *testing.T) {
	// Arrange
	r, tc := newRepository(t)
	tc.repositoryFiles.On("GetFile", testProject.ID, "VERSION", mock.Anything, mock.Anything).
		Return(&gl.File{Encoding: "base64", Content: "not base64!"}, &gl.Response{}, nil).Once()

	// Act
	_, err := worktreeHost{r}.Read(t.Context(), "VERSION", "develop")

	// Assert
	require.ErrorContains(t, err, `file "VERSION" on "develop"`)
}

func TestWorktreeHostStat(t *testing.T) {
	tests := []struct {
		name    string
		err     error
		want    lifecycle.File
		wantErr error
	}{
		{name: "a file that exists", want: lifecycle.File{Exists: true, Version: lastCommit}},
		{name: "a file that does not", err: gl.ErrNotFound},
		{name: "GitLab fails", err: errBoom, wantErr: errBoom},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Arrange
			r, tc := newRepository(t)
			tc.repositoryFiles.On("GetFileMetaData", testProject.ID, "VERSION", &gl.GetFileMetaDataOptions{Ref: new("develop")}, mock.Anything).
				Return(&gl.File{LastCommitID: lastCommit}, &gl.Response{}, tt.err).Once()

			// Act
			got, err := worktreeHost{r}.Stat(t.Context(), "VERSION", "develop")

			// Assert
			require.ErrorIs(t, err, tt.wantErr)
			assert.Equal(t, tt.want, got)
		})
	}
}

const commitURL = "https://gitlab.local/group/x/-/commit/" + testSHA

func TestWorktreeHostCommit(t *testing.T) {
	changes := []lifecycle.Change{
		{Path: "VERSION", Content: "2.0.0", Exists: true, Version: lastCommit},
		{Path: "NOTES", Content: "hi", Exists: true},
		{Path: "README.md", Content: "new"},
	}
	actions := []*gl.CommitActionOptions{
		{Action: gl.Ptr(gl.FileUpdate), FilePath: new("VERSION"), Content: new("2.0.0"), LastCommitID: new(lastCommit)},
		{Action: gl.Ptr(gl.FileUpdate), FilePath: new("NOTES"), Content: new("hi")},
		{Action: gl.Ptr(gl.FileCreate), FilePath: new("README.md"), Content: new("new")},
	}
	tests := []struct {
		name      string
		start     string
		wantStart *string
		wantUndo  func(tc *mockedGitLab)
	}{
		{name: "on an existing branch, which cleanup leaves alone", wantUndo: func(*mockedGitLab) {}},
		{
			name:      "creating the branch, which cleanup deletes",
			start:     "main",
			wantStart: new("main"),
			wantUndo: func(tc *mockedGitLab) {
				tc.branches.On("DeleteBranch", testProject.ID, "develop", mock.Anything).Return(&gl.Response{}, nil).Once()
			},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Arrange
			r, tc := newRepository(t)
			want := &gl.CreateCommitOptions{Branch: new("develop"), StartBranch: tt.wantStart, CommitMessage: new(commitMessage), Actions: actions}
			tc.commits.On("CreateCommit", testProject.ID, want, mock.Anything).Return(&gl.Commit{ID: testSHA, WebURL: commitURL, CreatedAt: &created}, &gl.Response{}, nil).Once()

			// Act
			got, err := worktreeHost{r}.Commit(t.Context(), "develop", tt.start, commitMessage, changes)

			// Assert
			require.NoError(t, err)
			assert.Equal(t, lifecycle.Commit{SHA: testSHA, URL: commitURL, At: created}, got)
			tt.wantUndo(tc)
			require.NoError(t, r.Cleanup(t.Context(), lifecycle.UndoOptions{}))
		})
	}
}

func TestWorktreeHostCommitFails(t *testing.T) {
	// Arrange
	r, tc := newRepository(t)
	tc.commits.On("CreateCommit", testProject.ID, mock.Anything, mock.Anything).Return(nil, &gl.Response{}, errBoom).Once()

	// Act
	_, err := worktreeHost{r}.Commit(t.Context(), "develop", "", commitMessage, nil)

	// Assert
	require.ErrorIs(t, err, errBoom)
	require.NoError(t, r.Cleanup(t.Context(), lifecycle.UndoOptions{}), "nothing to undo")
}

func TestRepositoryStagesAndCommitsThroughTheWorktree(t *testing.T) {
	// Arrange
	s := openState(t)
	r, tc := newRepositoryOn(t, s)
	tc.repositoryFiles.On("GetFileMetaData", testProject.ID, "VERSION", &gl.GetFileMetaDataOptions{Ref: new("main")}, mock.Anything).
		Return(&gl.File{LastCommitID: lastCommit}, &gl.Response{}, nil).Once()
	tc.branches.On("GetBranch", testProject.ID, "sauron/feature", mock.Anything).Return(nil, &gl.Response{}, gl.ErrNotFound).Once()
	want := &gl.CreateCommitOptions{
		Branch:        new("sauron/feature"),
		StartBranch:   new("main"),
		CommitMessage: new(commitMessage),
		Actions:       []*gl.CommitActionOptions{{Action: gl.Ptr(gl.FileUpdate), FilePath: new("VERSION"), Content: new("2.0.0"), LastCommitID: new(lastCommit)}},
	}
	tc.commits.On("CreateCommit", testProject.ID, want, mock.Anything).Return(&gl.Commit{ID: testSHA, CreatedAt: &created}, &gl.Response{}, nil).Once()
	ctx := t.Context()

	// Act
	_, err1 := r.NewBranch(ctx, "sauron/feature", "main")
	_, err2 := r.FileIsStagedWith(ctx, "VERSION", step.DocString{Content: "2.0.0"})
	_, err3 := r.CommitIsPushed(ctx)

	// Assert
	require.NoError(t, errors.Join(err1, err2, err3))
	ref, _ := s.GitRef()
	assert.Equal(t, step.GitRef{Branch: "sauron/feature", SHA: testSHA, Event: step.EventPush, At: created}, ref)
	tc.branches.On("DeleteBranch", testProject.ID, "sauron/feature", mock.Anything).Return(&gl.Response{}, nil).Once()
	require.NoError(t, r.Cleanup(t.Context(), lifecycle.UndoOptions{}), "cleanup deletes the new branch")
}

func TestRepositoryCleanupClosesMergeRequestsOnlyWhenAsked(t *testing.T) {
	tests := []struct {
		name  string
		opts  lifecycle.UndoOptions
		setup func(tc *mockedGitLab)
	}{
		{
			name: "the merge request is closed when asked",
			opts: lifecycle.UndoOptions{MergeRequests: true},
			setup: func(tc *mockedGitLab) {
				tc.mergeRequests.On("UpdateMergeRequest", testProject.ID, int64(12), &gl.UpdateMergeRequestOptions{StateEvent: new("close")}, mock.Anything).
					Return(&gl.MergeRequest{}, &gl.Response{}, nil).Once()
			},
		},
		{
			name:  "the merge request is left open otherwise, and the branch is still deleted",
			opts:  lifecycle.UndoOptions{},
			setup: func(*mockedGitLab) {},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Arrange
			r, tc := newRepository(t)
			tc.commits.On("CreateCommit", testProject.ID, mock.Anything, mock.Anything).Return(&gl.Commit{ID: testSHA}, &gl.Response{}, nil).Once()
			tc.mergeRequests.On("CreateMergeRequest", testProject.ID, mock.Anything, mock.Anything).Return(&gl.MergeRequest{IID: 12}, &gl.Response{}, nil).Once()
			_, err := worktreeHost{r}.Commit(t.Context(), "develop", "main", commitMessage, nil)
			require.NoError(t, err)
			_, err = worktreeHost{r}.OpenMergeRequest(t.Context(), "develop", "main")
			require.NoError(t, err)
			tt.setup(tc)
			tc.branches.On("DeleteBranch", testProject.ID, "develop", mock.Anything).Return(&gl.Response{}, nil).Once()

			// Act
			err = r.Cleanup(t.Context(), tt.opts)

			// Assert
			require.NoError(t, err)
		})
	}
}

func TestRepositoryCleanupFails(t *testing.T) {
	tests := []struct {
		name     string
		setup    func(tc *mockedGitLab)
		wantMsgs []string
	}{
		{
			name: "the merge request cannot be closed",
			setup: func(tc *mockedGitLab) {
				tc.mergeRequests.On("UpdateMergeRequest", testProject.ID, int64(12), mock.Anything, mock.Anything).Return(nil, &gl.Response{}, errBoom).Once()
				tc.branches.On("DeleteBranch", testProject.ID, "develop", mock.Anything).Return(&gl.Response{}, nil).Once()
			},
			wantMsgs: []string{"gitlab: close merge request !12"},
		},
		{
			name: "neither can be undone",
			setup: func(tc *mockedGitLab) {
				tc.mergeRequests.On("UpdateMergeRequest", testProject.ID, int64(12), mock.Anything, mock.Anything).Return(nil, &gl.Response{}, errBoom).Once()
				tc.branches.On("DeleteBranch", testProject.ID, "develop", mock.Anything).Return(&gl.Response{}, errBoom).Once()
			},
			wantMsgs: []string{"gitlab: close merge request !12", `gitlab: delete branch "develop"`},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Arrange
			r, tc := newRepository(t)
			tc.commits.On("CreateCommit", testProject.ID, mock.Anything, mock.Anything).Return(&gl.Commit{ID: testSHA}, &gl.Response{}, nil).Once()
			tc.mergeRequests.On("CreateMergeRequest", testProject.ID, mock.Anything, mock.Anything).Return(&gl.MergeRequest{IID: 12}, &gl.Response{}, nil).Once()
			_, err := worktreeHost{r}.Commit(t.Context(), "develop", "main", commitMessage, nil)
			require.NoError(t, err)
			_, err = worktreeHost{r}.OpenMergeRequest(t.Context(), "develop", "main")
			require.NoError(t, err)
			tt.setup(tc)

			// Act
			err = r.Cleanup(t.Context(), lifecycle.UndoOptions{MergeRequests: true})

			// Assert
			require.ErrorIs(t, err, errBoom)
			for _, want := range tt.wantMsgs {
				assert.ErrorContains(t, err, want)
			}
		})
	}
}
