package gitlab

import (
	"path"
	"testing"
	"time"

	"github.com/cucumber/godog"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	gl "gitlab.com/gitlab-org/api/client-go"
	gltest "gitlab.com/gitlab-org/api/client-go/testing"
	"go.uber.org/mock/gomock"

	"github.com/delfimarime/hecate/cli/pkg/sdk/workflow"
)

var mrCreated = time.Date(2026, 11, 20, 10, 0, 0, 0, time.UTC)

// newProjectAPI returns a GitlabAPI whose scenario named testProject and has run no
// action yet.
func newProjectAPI(t *testing.T) (*GitlabAPI, *gltest.TestClient) {
	tc := gltest.NewTestClient(t)
	api := New(tc.Client)
	api.state.project = testProject
	return api, tc
}

// stage stages a file the way FileIsStagedWith does.
func stage(t *testing.T, api *GitlabAPI, path, content string) {
	t.Helper()
	_, err := api.FileIsStagedWith(t.Context(), path, &godog.DocString{Content: content})
	require.NoError(t, err)
}

// expectFiles makes the files in exist present on ref, and every other file absent.
func expectFiles(tc *gltest.TestClient, ref string, exist ...string) {
	tc.MockRepositoryFiles.EXPECT().
		GetFileMetaData(testProject.ID, gomock.Any(), &gl.GetFileMetaDataOptions{Ref: gl.Ptr(ref)}, gomock.Any()).
		DoAndReturn(func(_ any, path string, _ *gl.GetFileMetaDataOptions, _ ...gl.RequestOptionFunc) (*gl.File, *gl.Response, error) {
			for _, e := range exist {
				if e == path {
					return &gl.File{FilePath: path}, &gl.Response{}, nil
				}
			}
			return nil, &gl.Response{}, gl.ErrNotFound
		}).
		AnyTimes()
}

// expectBranch makes the branch name exist or not.
func expectBranch(tc *gltest.TestClient, name string, exists bool) {
	call := tc.MockBranches.EXPECT().GetBranch(testProject.ID, name, gomock.Any())
	if exists {
		call.Return(&gl.Branch{Name: name}, &gl.Response{}, nil)
	} else {
		call.Return(nil, &gl.Response{}, gl.ErrNotFound)
	}
}

// expectCommit expects one commit with opts, answered with testSHA.
func expectCommit(tc *gltest.TestClient, opts *gl.CreateCommitOptions) {
	tc.MockCommits.EXPECT().
		CreateCommit(testProject.ID, opts, gomock.Any()).
		Return(&gl.Commit{ID: testSHA, CreatedAt: &mrCreated}, &gl.Response{}, nil)
}

// expectMergeRequest expects a merge request from source into target, answered as !12.
func expectMergeRequest(tc *gltest.TestClient, source, target string) {
	tc.MockMergeRequests.EXPECT().
		CreateMergeRequest(testProject.ID, &gl.CreateMergeRequestOptions{
			Title:        gl.Ptr("Hecate: " + source + " into " + target),
			SourceBranch: gl.Ptr(source),
			TargetBranch: gl.Ptr(target),
		}, gomock.Any()).
		Return(&gl.MergeRequest{BasicMergeRequest: gl.BasicMergeRequest{IID: 12, SourceBranch: source, CreatedAt: &mrCreated}}, &gl.Response{}, nil)
}

func action(a gl.FileActionValue, path, content string) *gl.CommitActionOptions {
	return &gl.CommitActionOptions{Action: gl.Ptr(a), FilePath: gl.Ptr(path), Content: gl.Ptr(content)}
}

func commitOn(branch, start string, actions ...*gl.CommitActionOptions) *gl.CreateCommitOptions {
	opts := &gl.CreateCommitOptions{Branch: gl.Ptr(branch), CommitMessage: gl.Ptr(commitMessage), Actions: actions}
	if start != "" {
		opts.StartBranch = gl.Ptr(start)
	}
	return opts
}

func openMR(iid int64, source string) *gl.MergeRequest {
	return &gl.MergeRequest{BasicMergeRequest: gl.BasicMergeRequest{IID: iid, SourceBranch: source, State: "opened"}}
}

func TestGitlabAPIMergeRequestIsOpen(t *testing.T) {
	tests := []struct {
		name    string
		state   string
		branch  *workBranch
		wantErr error
	}{
		{name: "an open merge request", state: "opened"},
		{name: "a merged merge request", state: "merged", wantErr: ErrMergeRequestNotOpen},
		{name: "a closed merge request", state: "closed", wantErr: ErrMergeRequestNotOpen},
		{name: "the context already names a branch", state: "opened", branch: &workBranch{name: "develop"}, wantErr: ErrBranchNamed},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Arrange
			api, tc := newProjectAPI(t)
			api.state.branch = tt.branch
			mr := &gl.MergeRequest{BasicMergeRequest: gl.BasicMergeRequest{IID: 42, State: tt.state}}
			tc.MockMergeRequests.EXPECT().GetMergeRequest(testProject.ID, int64(42), nil, gomock.Any()).Return(mr, &gl.Response{}, nil)

			// Act
			_, err := api.MergeRequestIsOpen(t.Context(), 42)

			// Assert
			require.ErrorIs(t, err, tt.wantErr)
			if tt.wantErr == nil {
				assert.Same(t, mr, api.state.mergeRequest)
			} else {
				assert.Nil(t, api.state.mergeRequest)
			}
		})
	}
}

func TestGitlabAPIBranch(t *testing.T) {
	tests := []struct {
		name       string
		exists     bool
		setup      func(*GitlabAPI)
		wantErr    error
		wantBranch *workBranch
	}{
		{name: "an existing branch", exists: true, setup: func(*GitlabAPI) {}, wantBranch: &workBranch{name: "develop"}},
		{name: "a branch that does not exist", setup: func(*GitlabAPI) {}, wantErr: gl.ErrNotFound},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Arrange
			api, tc := newProjectAPI(t)
			tt.setup(api)
			expectBranch(tc, "develop", tt.exists)

			// Act
			_, err := api.Branch(t.Context(), "develop")

			// Assert
			require.ErrorIs(t, err, tt.wantErr)
			assert.Equal(t, tt.wantBranch, api.state.branch)
		})
	}
}

func TestGitlabAPINewBranch(t *testing.T) {
	// Arrange
	// No expectations are set: a new branch is created lazily.
	api, _ := newProjectAPI(t)

	// Act
	_, err := api.NewBranch(t.Context(), "hecate/feature", "main")

	// Assert
	require.NoError(t, err)
	assert.Equal(t, &workBranch{name: "hecate/feature", base: "main"}, api.state.branch)
}

func TestGitlabAPINewBranchMatching(t *testing.T) {
	tests := []struct {
		pattern string
		wantErr error
	}{
		{pattern: "release/*"},
		{pattern: "release/[0-9]", wantErr: workflow.ErrUnsupportedPattern},
	}
	for _, tt := range tests {
		t.Run(tt.pattern, func(t *testing.T) {
			// Arrange
			api, _ := newProjectAPI(t)

			// Act
			_, err := api.NewBranchMatching(t.Context(), tt.pattern, "main")

			// Assert
			require.ErrorIs(t, err, tt.wantErr)
			if tt.wantErr == nil {
				matched, _ := path.Match(tt.pattern, api.state.branch.name)
				assert.True(t, matched, "branch %q", api.state.branch.name)
				assert.Equal(t, "main", api.state.branch.base)
			}
		})
	}
}

func TestGitlabAPIBranchIsNamedOnce(t *testing.T) {
	tests := []struct {
		name  string
		setup func(*GitlabAPI)
	}{
		{"a branch named before", func(a *GitlabAPI) { a.state.branch = &workBranch{name: "develop"} }},
		{"a merge request named before", func(a *GitlabAPI) { a.state.mergeRequest = openMR(42, "feature") }},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Arrange
			// No expectations are set: the sentence must fail before calling GitLab.
			api, _ := newProjectAPI(t)
			tt.setup(api)

			// Act
			_, errBranch := api.Branch(t.Context(), "main")
			_, errNew := api.NewBranch(t.Context(), "hecate/x", "main")

			// Assert
			require.ErrorIs(t, errBranch, ErrBranchNamed)
			require.ErrorIs(t, errNew, ErrBranchNamed)
		})
	}
}

func TestGitlabAPICommitIsPushedToAnExistingBranch(t *testing.T) {
	// Arrange
	api, tc := newProjectAPI(t)
	api.state.branch = &workBranch{name: "develop"}
	expectFiles(tc, "develop", "README.md")
	stage(t, api, "VERSION", "1.0.0")
	stage(t, api, "README.md", "hello")
	expectCommit(tc, commitOn("develop", "", action(gl.FileCreate, "VERSION", "1.0.0"), action(gl.FileUpdate, "README.md", "hello")))

	// Act
	_, err := api.CommitIsPushed(t.Context(), nil)

	// Assert
	require.NoError(t, err)
	assert.Equal(t, &trigger{sha: testSHA}, api.state.trigger)
	assert.Equal(t, []Resource{{Kind: KindCommit, Project: testProject.ID, Ref: testSHA}}, api.state.Resources())
	assert.Empty(t, api.state.Commits(), "the staged changes are sent")
}

func TestGitlabAPICommitIsPushedToANewBranch(t *testing.T) {
	// Arrange
	api, tc := newProjectAPI(t)
	api.state.branch = &workBranch{name: "hecate/feature", base: "main"}
	expectFiles(tc, "main", "VERSION")
	stage(t, api, "VERSION", "1.0.0")
	expectBranch(tc, "hecate/feature", false)
	expectCommit(tc, commitOn("hecate/feature", "main", action(gl.FileUpdate, "VERSION", "1.0.0")))

	// Act
	_, err := api.CommitIsPushed(t.Context(), nil)

	// Assert
	require.NoError(t, err)
	assert.Equal(t, &trigger{sha: testSHA}, api.state.trigger)
	assert.Equal(t, []Resource{{Kind: KindBranch, Project: testProject.ID, Ref: "hecate/feature"}}, api.state.Resources())
	assert.False(t, api.state.branch.isNew(), "the commit created the branch")
}

func TestGitlabAPICommitIsPushedToTheMergeRequest(t *testing.T) {
	// Arrange
	api, tc := newProjectAPI(t)
	api.state.mergeRequest = openMR(42, "feature")
	expectFiles(tc, "feature", "pom.xml")
	stage(t, api, "pom.xml", "<project/>")
	expectCommit(tc, commitOn("feature", "", action(gl.FileUpdate, "pom.xml", "<project/>")))

	// Act
	_, err := api.CommitIsPushed(t.Context(), nil)

	// Assert
	require.NoError(t, err)
	assert.Equal(t, &trigger{mergeRequest: 42, after: mrCreated}, api.state.trigger)
}

func TestGitlabAPICommitIsPushedRejections(t *testing.T) {
	tests := []struct {
		name    string
		setup   func(*testing.T, *GitlabAPI, *gltest.TestClient)
		params  *godog.Table
		wantErr error
	}{
		{
			name:    "no branch",
			setup:   func(_ *testing.T, a *GitlabAPI, _ *gltest.TestClient) { a.state.withCommit(action(gl.FileCreate, "VERSION", "2")) },
			wantErr: ErrNoBranch,
		},
		{
			name:    "nothing staged",
			setup:   func(_ *testing.T, a *GitlabAPI, _ *gltest.TestClient) { a.state.branch = &workBranch{name: "develop"} },
			wantErr: ErrNoChanges,
		},
		{
			name: "a second commit",
			setup: func(_ *testing.T, a *GitlabAPI, _ *gltest.TestClient) {
				a.state.branch = &workBranch{name: "develop"}
				a.state.withCommit(action(gl.FileCreate, "VERSION", "2"))
				a.state.committed = true
			},
			wantErr: ErrSecondCommit,
		},
		{
			name: "a new branch that already exists",
			setup: func(_ *testing.T, a *GitlabAPI, tc *gltest.TestClient) {
				a.state.branch = &workBranch{name: "main", base: "develop"}
				a.state.withCommit(action(gl.FileCreate, "VERSION", "2"))
				expectBranch(tc, "main", true)
			},
			wantErr: ErrBranchExists,
		},
		{
			name:    "parameters",
			setup:   func(t *testing.T, a *GitlabAPI, _ *gltest.TestClient) { a.state.branch = &workBranch{name: "develop"} },
			params:  gherkinTable([]string{"name", "value"}, []string{"TARGET", "staging"}),
			wantErr: ErrUnsupported,
		},
		{
			name:    "no project",
			setup:   func(_ *testing.T, a *GitlabAPI, _ *gltest.TestClient) { a.state.project = nil },
			wantErr: ErrNoProject,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Arrange
			api, tc := newProjectAPI(t)
			tt.setup(t, api, tc)

			// Act
			_, err := api.CommitIsPushed(t.Context(), tt.params)

			// Assert
			require.ErrorIs(t, err, tt.wantErr)
			assert.Nil(t, api.state.trigger)
		})
	}
}

func TestGitlabAPIMergeRequestIsOpenedInto(t *testing.T) {
	tests := []struct {
		name          string
		branch        workBranch
		staged        bool
		setup         func(*gltest.TestClient)
		wantResources []Resource
	}{
		{
			name:          "from an existing branch, in place",
			branch:        workBranch{name: "develop"},
			setup:         func(*gltest.TestClient) {},
			wantResources: []Resource{{Kind: KindMergeRequest, Project: testProject.ID, ID: 12}},
		},
		{
			name:   "from an existing branch, with file changes committed first",
			branch: workBranch{name: "develop"},
			staged: true,
			setup: func(tc *gltest.TestClient) {
				expectFiles(tc, "develop")
				expectCommit(tc, commitOn("develop", "", action(gl.FileCreate, "VERSION", "1.0.0")))
			},
			wantResources: []Resource{
				{Kind: KindCommit, Project: testProject.ID, Ref: testSHA},
				{Kind: KindMergeRequest, Project: testProject.ID, ID: 12},
			},
		},
		{
			name:   "from a new branch, created by its commit",
			branch: workBranch{name: "develop", base: "main"},
			staged: true,
			setup: func(tc *gltest.TestClient) {
				expectBranch(tc, "develop", false)
				expectFiles(tc, "main")
				expectCommit(tc, commitOn("develop", "main", action(gl.FileCreate, "VERSION", "1.0.0")))
			},
			wantResources: []Resource{
				{Kind: KindBranch, Project: testProject.ID, Ref: "develop"},
				{Kind: KindMergeRequest, Project: testProject.ID, ID: 12},
			},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Arrange
			api, tc := newProjectAPI(t)
			b := tt.branch
			api.state.branch = &b
			tt.setup(tc)
			if tt.staged {
				stage(t, api, "VERSION", "1.0.0")
			}
			expectMergeRequest(tc, "develop", "main")

			// Act
			_, err := api.MergeRequestIsOpenedInto(t.Context(), "main", nil)

			// Assert
			require.NoError(t, err)
			assert.Equal(t, int64(12), api.state.mergeRequest.IID)
			assert.Equal(t, &trigger{mergeRequest: 12, after: mrCreated}, api.state.trigger)
			assert.Equal(t, tt.wantResources, api.state.Resources())
		})
	}
}

func TestGitlabAPIMergeRequestIsOpenedIntoRejections(t *testing.T) {
	tests := []struct {
		name    string
		setup   func(*GitlabAPI)
		params  *godog.Table
		wantErr error
	}{
		{
			name:    "the context already names a merge request",
			setup:   func(a *GitlabAPI) { a.state.mergeRequest = openMR(42, "feature") },
			wantErr: ErrMergeRequestExists,
		},
		{name: "no branch", setup: func(*GitlabAPI) {}, wantErr: ErrNoBranch},
		{
			name:    "parameters",
			setup:   func(a *GitlabAPI) { a.state.branch = &workBranch{name: "develop"} },
			params:  gherkinTable([]string{"name", "value"}),
			wantErr: ErrUnsupported,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Arrange
			// No expectations are set: the action must fail before calling GitLab.
			api, _ := newProjectAPI(t)
			tt.setup(api)

			// Act
			_, err := api.MergeRequestIsOpenedInto(t.Context(), "main", tt.params)

			// Assert
			require.ErrorIs(t, err, tt.wantErr)
		})
	}
}

func TestGitlabAPIMergeRequestFromANewBranchNeedsChanges(t *testing.T) {
	// Arrange
	api, tc := newProjectAPI(t)
	api.state.branch = &workBranch{name: "hecate/feature", base: "main"}
	expectBranch(tc, "hecate/feature", false)

	// Act
	_, err := api.MergeRequestIsOpenedInto(t.Context(), "main", nil)

	// Assert
	require.ErrorIs(t, err, ErrNoChanges)
}
