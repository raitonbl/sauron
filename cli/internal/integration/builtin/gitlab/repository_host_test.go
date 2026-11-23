package gitlab

import (
	"encoding/base64"
	"errors"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	gl "gitlab.com/gitlab-org/api/client-go"
	gltest "gitlab.com/gitlab-org/api/client-go/testing"
	"go.uber.org/mock/gomock"

	"github.com/delfimarime/sauron/cli/internal/integration/service/lifecycle"
	"github.com/delfimarime/sauron/plugin-sdk/step"
)

const lastCommit = "c0ffee"

var (
	created   = time.Date(2026, 11, 20, 10, 0, 0, 0, time.UTC)
	errGitLab = errors.New("500 Internal Server Error")
)

func TestHostRequire(t *testing.T) {
	tests := []struct {
		name    string
		project *gl.Project
		wantErr error
	}{
		{name: "the project is named", project: testProject},
		{name: "no project yet", wantErr: ErrNoProject},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Arrange
			r, _ := newRepository(t)
			r.state.project = tt.project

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
		err     error
		want    bool
		wantErr error
	}{
		{name: "it exists", want: true},
		{name: "it does not", err: gl.ErrNotFound},
		{name: "GitLab fails", err: errGitLab, wantErr: errGitLab},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Arrange
			r, tc := newRepository(t)
			tc.MockBranches.EXPECT().GetBranch(testProject.ID, "develop", gomock.Any()).Return(&gl.Branch{Name: "develop"}, &gl.Response{}, tt.err)

			// Act
			got, err := host{r}.BranchExists(t.Context(), "develop")

			// Assert
			require.ErrorIs(t, err, tt.wantErr)
			assert.Equal(t, tt.want, got)
		})
	}
}

func TestHostMergeRequest(t *testing.T) {
	tests := []struct {
		name  string
		state string
		want  lifecycle.MergeRequest
	}{
		{name: "an open merge request", state: "opened", want: lifecycle.MergeRequest{ID: 42, SourceBranch: "feature", Open: true, State: "opened", SHA: testSHA, At: created}},
		{name: "a merged one", state: "merged", want: lifecycle.MergeRequest{ID: 42, SourceBranch: "feature", State: "merged", SHA: testSHA, At: created}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Arrange
			r, tc := newRepository(t)
			tc.MockMergeRequests.EXPECT().GetMergeRequest(testProject.ID, int64(42), nil, gomock.Any()).
				Return(&gl.MergeRequest{IID: 42, SourceBranch: "feature", State: tt.state, SHA: testSHA, CreatedAt: &created}, &gl.Response{}, nil)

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
	r, tc := newRepository(t)
	tc.MockMergeRequests.EXPECT().
		CreateMergeRequest(testProject.ID, &gl.CreateMergeRequestOptions{
			Title:        new("Sauron: develop into main"),
			SourceBranch: new("develop"),
			TargetBranch: new("main"),
		}, gomock.Any()).
		Return(&gl.MergeRequest{IID: 12, SourceBranch: "develop", State: "opened", SHA: testSHA, CreatedAt: &created}, &gl.Response{}, nil)

	// Act
	got, err := host{r}.OpenMergeRequest(t.Context(), "develop", "main")

	// Assert
	require.NoError(t, err)
	assert.Equal(t, lifecycle.MergeRequest{ID: 12, SourceBranch: "develop", Open: true, State: "opened", SHA: testSHA, At: created}, got)
	tc.MockMergeRequests.EXPECT().
		UpdateMergeRequest(testProject.ID, int64(12), &gl.UpdateMergeRequestOptions{StateEvent: new("close")}, gomock.Any()).
		Return(&gl.MergeRequest{}, &gl.Response{}, nil)
	require.NoError(t, r.Cleanup(t.Context(), lifecycle.UndoOptions{MergeRequests: true}), "cleanup closes the merge request")
}

func TestHostRead(t *testing.T) {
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
			tc.MockRepositoryFiles.EXPECT().GetFile(testProject.ID, "VERSION", &gl.GetFileOptions{Ref: new("develop")}, gomock.Any()).
				Return(&gl.File{Encoding: tt.encoding, Content: tt.content, LastCommitID: lastCommit}, &gl.Response{}, nil)

			// Act
			got, err := host{r}.Read(t.Context(), "VERSION", "develop")

			// Assert
			require.NoError(t, err)
			assert.Equal(t, lifecycle.File{Exists: true, Content: "1.0.0", Version: lastCommit}, got)
		})
	}
}

func TestHostReadFailures(t *testing.T) {
	tests := []struct {
		name    string
		err     error
		wantErr error
	}{
		{name: "a file that does not exist", err: gl.ErrNotFound, wantErr: lifecycle.ErrFileNotFound},
		{name: "a server error", err: errGitLab, wantErr: errGitLab},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Arrange
			r, tc := newRepository(t)
			tc.MockRepositoryFiles.EXPECT().GetFile(testProject.ID, "VERSION", gomock.Any(), gomock.Any()).
				Return(nil, &gl.Response{}, tt.err)

			// Act
			_, err := host{r}.Read(t.Context(), "VERSION", "develop")

			// Assert
			require.ErrorIs(t, err, tt.wantErr)
			assert.Equal(t, errors.Is(tt.err, gl.ErrNotFound), errors.Is(err, lifecycle.ErrFileNotFound))
		})
	}
}

func TestHostReadRejectsBadBase64(t *testing.T) {
	// Arrange
	r, tc := newRepository(t)
	tc.MockRepositoryFiles.EXPECT().GetFile(testProject.ID, "VERSION", gomock.Any(), gomock.Any()).
		Return(&gl.File{Encoding: "base64", Content: "not base64!"}, &gl.Response{}, nil)

	// Act
	_, err := host{r}.Read(t.Context(), "VERSION", "develop")

	// Assert
	require.ErrorContains(t, err, `file "VERSION" on "develop"`)
}

func TestHostStat(t *testing.T) {
	tests := []struct {
		name    string
		err     error
		want    lifecycle.File
		wantErr error
	}{
		{name: "a file that exists", want: lifecycle.File{Exists: true, Version: lastCommit}},
		{name: "a file that does not", err: gl.ErrNotFound},
		{name: "GitLab fails", err: errGitLab, wantErr: errGitLab},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Arrange
			r, tc := newRepository(t)
			tc.MockRepositoryFiles.EXPECT().GetFileMetaData(testProject.ID, "VERSION", &gl.GetFileMetaDataOptions{Ref: new("develop")}, gomock.Any()).
				Return(&gl.File{LastCommitID: lastCommit}, &gl.Response{}, tt.err)

			// Act
			got, err := host{r}.Stat(t.Context(), "VERSION", "develop")

			// Assert
			require.ErrorIs(t, err, tt.wantErr)
			assert.Equal(t, tt.want, got)
		})
	}
}

func TestHostCommit(t *testing.T) {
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
		wantUndo  func(tc *gltest.TestClient)
	}{
		{name: "on an existing branch, which cleanup leaves alone", wantUndo: func(*gltest.TestClient) {}},
		{
			name:      "creating the branch, which cleanup deletes",
			start:     "main",
			wantStart: new("main"),
			wantUndo: func(tc *gltest.TestClient) {
				tc.MockBranches.EXPECT().DeleteBranch(testProject.ID, "develop", gomock.Any()).Return(&gl.Response{}, nil)
			},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Arrange
			r, tc := newRepository(t)
			want := &gl.CreateCommitOptions{Branch: new("develop"), StartBranch: tt.wantStart, CommitMessage: new(lifecycle.CommitMessage), Actions: actions}
			tc.MockCommits.EXPECT().CreateCommit(testProject.ID, want, gomock.Any()).Return(&gl.Commit{ID: testSHA, CreatedAt: &created}, &gl.Response{}, nil)

			// Act
			got, err := host{r}.Commit(t.Context(), "develop", tt.start, changes)

			// Assert
			require.NoError(t, err)
			assert.Equal(t, lifecycle.Commit{SHA: testSHA, At: created}, got)
			tt.wantUndo(tc)
			require.NoError(t, r.Cleanup(t.Context(), lifecycle.UndoOptions{}))
		})
	}
}

func TestHostCommitFails(t *testing.T) {
	// Arrange
	r, tc := newRepository(t)
	tc.MockCommits.EXPECT().CreateCommit(testProject.ID, gomock.Any(), gomock.Any()).Return(nil, &gl.Response{}, errGitLab)

	// Act
	_, err := host{r}.Commit(t.Context(), "develop", "", nil)

	// Assert
	require.ErrorIs(t, err, errGitLab)
	require.NoError(t, r.Cleanup(t.Context(), lifecycle.UndoOptions{}), "nothing to undo")
}

func TestRepositoryStagesAndCommitsThroughTheWorktree(t *testing.T) {
	// Arrange
	s := openState(t)
	r, tc := newRepositoryOn(t, s)
	tc.MockRepositoryFiles.EXPECT().GetFileMetaData(testProject.ID, "VERSION", &gl.GetFileMetaDataOptions{Ref: new("main")}, gomock.Any()).
		Return(&gl.File{LastCommitID: lastCommit}, &gl.Response{}, nil)
	tc.MockBranches.EXPECT().GetBranch(testProject.ID, "sauron/feature", gomock.Any()).Return(nil, &gl.Response{}, gl.ErrNotFound)
	want := &gl.CreateCommitOptions{
		Branch:        new("sauron/feature"),
		StartBranch:   new("main"),
		CommitMessage: new(lifecycle.CommitMessage),
		Actions:       []*gl.CommitActionOptions{{Action: gl.Ptr(gl.FileUpdate), FilePath: new("VERSION"), Content: new("2.0.0"), LastCommitID: new(lastCommit)}},
	}
	tc.MockCommits.EXPECT().CreateCommit(testProject.ID, want, gomock.Any()).Return(&gl.Commit{ID: testSHA, CreatedAt: &created}, &gl.Response{}, nil)
	ctx := t.Context()

	// Act
	_, err1 := r.NewBranch(ctx, "sauron/feature", "main")
	_, err2 := r.FileIsStagedWith(ctx, "VERSION", step.DocString{Content: "2.0.0"})
	_, err3 := r.CommitIsPushed(ctx)

	// Assert
	require.NoError(t, errors.Join(err1, err2, err3))
	ref, _ := s.GitRef()
	assert.Equal(t, step.GitRef{Branch: "sauron/feature", SHA: testSHA, Event: step.EventPush, At: created}, ref)
	tc.MockBranches.EXPECT().DeleteBranch(testProject.ID, "sauron/feature", gomock.Any()).Return(&gl.Response{}, nil)
	require.NoError(t, r.Cleanup(t.Context(), lifecycle.UndoOptions{}), "cleanup deletes the new branch")
}

func TestRepositoryCleanupClosesMergeRequestsOnlyWhenAsked(t *testing.T) {
	tests := []struct {
		name  string
		opts  lifecycle.UndoOptions
		setup func(tc *gltest.TestClient)
	}{
		{
			name: "the merge request is closed when asked",
			opts: lifecycle.UndoOptions{MergeRequests: true},
			setup: func(tc *gltest.TestClient) {
				tc.MockMergeRequests.EXPECT().
					UpdateMergeRequest(testProject.ID, int64(12), &gl.UpdateMergeRequestOptions{StateEvent: new("close")}, gomock.Any()).
					Return(&gl.MergeRequest{}, &gl.Response{}, nil)
			},
		},
		{
			name:  "the merge request is left open otherwise, and the branch is still deleted",
			opts:  lifecycle.UndoOptions{},
			setup: func(*gltest.TestClient) {},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Arrange
			r, tc := newRepository(t)
			tc.MockCommits.EXPECT().CreateCommit(testProject.ID, gomock.Any(), gomock.Any()).Return(&gl.Commit{ID: testSHA}, &gl.Response{}, nil)
			tc.MockMergeRequests.EXPECT().CreateMergeRequest(testProject.ID, gomock.Any(), gomock.Any()).Return(&gl.MergeRequest{IID: 12}, &gl.Response{}, nil)
			_, err := host{r}.Commit(t.Context(), "develop", "main", nil)
			require.NoError(t, err)
			_, err = host{r}.OpenMergeRequest(t.Context(), "develop", "main")
			require.NoError(t, err)
			tt.setup(tc)
			tc.MockBranches.EXPECT().DeleteBranch(testProject.ID, "develop", gomock.Any()).Return(&gl.Response{}, nil)

			// Act
			err = r.Cleanup(t.Context(), tt.opts)

			// Assert
			require.NoError(t, err)
		})
	}
}

func TestRepositoryCleanupFails(t *testing.T) {
	tests := []struct {
		name    string
		setup   func(tc *gltest.TestClient)
		wantErr []string
	}{
		{
			name: "the merge request cannot be closed",
			setup: func(tc *gltest.TestClient) {
				tc.MockMergeRequests.EXPECT().UpdateMergeRequest(testProject.ID, int64(12), gomock.Any(), gomock.Any()).Return(nil, &gl.Response{}, errGitLab)
				tc.MockBranches.EXPECT().DeleteBranch(testProject.ID, "develop", gomock.Any()).Return(&gl.Response{}, nil)
			},
			wantErr: []string{"gitlab: close merge request !12"},
		},
		{
			name: "neither can be undone",
			setup: func(tc *gltest.TestClient) {
				tc.MockMergeRequests.EXPECT().UpdateMergeRequest(testProject.ID, int64(12), gomock.Any(), gomock.Any()).Return(nil, &gl.Response{}, errGitLab)
				tc.MockBranches.EXPECT().DeleteBranch(testProject.ID, "develop", gomock.Any()).Return(&gl.Response{}, errGitLab)
			},
			wantErr: []string{"gitlab: close merge request !12", `gitlab: delete branch "develop"`},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Arrange
			r, tc := newRepository(t)
			tc.MockCommits.EXPECT().CreateCommit(testProject.ID, gomock.Any(), gomock.Any()).Return(&gl.Commit{ID: testSHA}, &gl.Response{}, nil)
			tc.MockMergeRequests.EXPECT().CreateMergeRequest(testProject.ID, gomock.Any(), gomock.Any()).Return(&gl.MergeRequest{IID: 12}, &gl.Response{}, nil)
			_, err := host{r}.Commit(t.Context(), "develop", "main", nil)
			require.NoError(t, err)
			_, err = host{r}.OpenMergeRequest(t.Context(), "develop", "main")
			require.NoError(t, err)
			tt.setup(tc)

			// Act
			err = r.Cleanup(t.Context(), lifecycle.UndoOptions{MergeRequests: true})

			// Assert
			require.ErrorIs(t, err, errGitLab)
			for _, want := range tt.wantErr {
				assert.ErrorContains(t, err, want)
			}
		})
	}
}
