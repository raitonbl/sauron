package gitlab

import (
	"encoding/base64"
	"testing"

	"github.com/cucumber/godog"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	gl "gitlab.com/gitlab-org/api/client-go"
	gltest "gitlab.com/gitlab-org/api/client-go/testing"
	"go.uber.org/mock/gomock"

	"github.com/delfimarime/hecate/cli/pkg/sdk/plugin/manifest"
)

const lastCommit = "c0ffee"

// expectFile serves path on ref with content, last changed in lastCommit.
func expectFile(tc *gltest.TestClient, path, ref, content string) {
	tc.MockRepositoryFiles.EXPECT().
		GetFile(testProject.ID, path, &gl.GetFileOptions{Ref: gl.Ptr(ref)}, gomock.Any()).
		Return(&gl.File{
			FilePath:     path,
			Encoding:     "base64",
			Content:      base64.StdEncoding.EncodeToString([]byte(content)),
			LastCommitID: lastCommit,
		}, &gl.Response{}, nil)
}

// updated is the staged update of path to content, guarded by lastCommit.
func updated(path, content string) *gl.CommitActionOptions {
	return &gl.CommitActionOptions{Action: gl.Ptr(gl.FileUpdate), FilePath: gl.Ptr(path), Content: gl.Ptr(content), LastCommitID: gl.Ptr(lastCommit)}
}

func TestGitlabAPIFileIsStagedWith(t *testing.T) {
	tests := []struct {
		name   string
		branch workBranch
		setup  func(*gltest.TestClient)
		want   *gl.CommitActionOptions
	}{
		{
			name:   "a file that exists is updated",
			branch: workBranch{name: "develop"},
			setup: func(tc *gltest.TestClient) {
				tc.MockRepositoryFiles.EXPECT().
					GetFileMetaData(testProject.ID, "VERSION", &gl.GetFileMetaDataOptions{Ref: gl.Ptr("develop")}, gomock.Any()).
					Return(&gl.File{LastCommitID: lastCommit}, &gl.Response{}, nil)
			},
			want: updated("VERSION", "1.0.0"),
		},
		{
			name:   "a file that does not exist is created, read from a new branch's base",
			branch: workBranch{name: "hecate/x", base: "main"},
			setup:  func(tc *gltest.TestClient) { expectFiles(tc, "main") },
			want:   action(gl.FileCreate, "VERSION", "1.0.0"),
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Arrange
			api, tc := newProjectAPI(t)
			b := tt.branch
			api.state.branch = &b
			tt.setup(tc)

			// Act
			_, err := api.FileIsStagedWith(t.Context(), "VERSION", &godog.DocString{Content: "1.0.0"})

			// Assert
			require.NoError(t, err)
			assert.Equal(t, []*gl.CommitActionOptions{tt.want}, api.state.Commits())
		})
	}
}

func TestGitlabAPIFileIsStagedWithRejections(t *testing.T) {
	tests := []struct {
		name    string
		setup   func(*GitlabAPI)
		content *godog.DocString
		wantErr error
	}{
		{name: "no doc string", setup: func(a *GitlabAPI) { a.state.branch = &workBranch{name: "develop"} }},
		{name: "no branch", setup: func(*GitlabAPI) {}, content: &godog.DocString{Content: "1"}, wantErr: ErrNoBranch},
		{name: "no project", setup: func(a *GitlabAPI) { a.state.project = nil }, content: &godog.DocString{Content: "1"}, wantErr: ErrNoProject},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Arrange
			// No expectations are set: the sentence must fail before calling GitLab.
			api, _ := newProjectAPI(t)
			tt.setup(api)

			// Act
			_, err := api.FileIsStagedWith(t.Context(), "VERSION", tt.content)

			// Assert
			require.Error(t, err)
			if tt.wantErr != nil {
				require.ErrorIs(t, err, tt.wantErr)
			}
			assert.Empty(t, api.state.Commits())
		})
	}
}

func TestGitlabAPIVersionIsStagedAs(t *testing.T) {
	tests := []struct {
		name    string
		path    string
		content string
		stage   func(*GitlabAPI, *testing.T) error
		want    string
	}{
		{
			name: "npm, root", path: "package.json", content: `{"version": "1.0.0"}`,
			stage: func(a *GitlabAPI, t *testing.T) error {
				_, err := a.NpmPackageVersionIsStagedAs(t.Context(), "1.2.0")
				return err
			},
			want: `{"version": "1.2.0"}`,
		},
		{
			name: "npm, in a path", path: "web/package.json", content: `{"version": "1.0.0"}`,
			stage: func(a *GitlabAPI, t *testing.T) error {
				_, err := a.NpmPackageVersionInIsStagedAs(t.Context(), "web/package.json", "1.2.0")
				return err
			},
			want: `{"version": "1.2.0"}`,
		},
		{
			name: "maven, root", path: "pom.xml", content: `<project><version>1</version></project>`,
			stage: func(a *GitlabAPI, t *testing.T) error {
				_, err := a.MavenProjectVersionIsStagedAs(t.Context(), "2.0.0")
				return err
			},
			want: `<project><version>2.0.0</version></project>`,
		},
		{
			name: "maven, in a path", path: "core/pom.xml", content: `<project><version>1</version></project>`,
			stage: func(a *GitlabAPI, t *testing.T) error {
				_, err := a.MavenProjectVersionInIsStagedAs(t.Context(), "core/pom.xml", "2.0.0")
				return err
			},
			want: `<project><version>2.0.0</version></project>`,
		},
		{
			name: "go, root", path: "go.mod", content: "module x\n\ngo 1.22\n",
			stage: func(a *GitlabAPI, t *testing.T) error {
				_, err := a.GoVersionIsStagedAs(t.Context(), "1.24")
				return err
			},
			want: "module x\n\ngo 1.24\n",
		},
		{
			name: "go, in a path", path: "api/go.mod", content: "module x\n\ngo 1.22\n",
			stage: func(a *GitlabAPI, t *testing.T) error {
				_, err := a.GoVersionInIsStagedAs(t.Context(), "api/go.mod", "1.24")
				return err
			},
			want: "module x\n\ngo 1.24\n",
		},
		{
			name: "toolchain, root", path: "go.mod", content: "module x\n\ngo 1.22\n",
			stage: func(a *GitlabAPI, t *testing.T) error {
				_, err := a.GoToolchainIsStagedAs(t.Context(), "go1.24.2")
				return err
			},
			want: "module x\n\ngo 1.22\n\ntoolchain go1.24.2\n",
		},
		{
			name: "toolchain, in a path", path: "api/go.mod", content: "module x\n\ngo 1.22\n",
			stage: func(a *GitlabAPI, t *testing.T) error {
				_, err := a.GoToolchainInIsStagedAs(t.Context(), "api/go.mod", "go1.24.2")
				return err
			},
			want: "module x\n\ngo 1.22\n\ntoolchain go1.24.2\n",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Arrange
			api, tc := newProjectAPI(t)
			api.state.branch = &workBranch{name: "develop"}
			expectFile(tc, tt.path, "develop", tt.content)

			// Act
			err := tt.stage(api, t)

			// Assert
			require.NoError(t, err)
			assert.Equal(t, []*gl.CommitActionOptions{updated(tt.path, tt.want)}, api.state.Commits())
		})
	}
}

func TestGitlabAPIVersionsOfOneFileBuildOnEachOther(t *testing.T) {
	// Arrange
	// go.mod is read once: the toolchain edits the staged go version.
	api, tc := newProjectAPI(t)
	api.state.branch = &workBranch{name: "hecate/x", base: "main"}
	expectFile(tc, "go.mod", "main", "module x\n\ngo 1.22\n")

	// Act
	_, errGo := api.GoVersionIsStagedAs(t.Context(), "1.24")
	_, errToolchain := api.GoToolchainIsStagedAs(t.Context(), "go1.24.2")

	// Assert
	require.NoError(t, errGo)
	require.NoError(t, errToolchain)
	assert.Equal(t, []*gl.CommitActionOptions{updated("go.mod", "module x\n\ngo 1.24\n\ntoolchain go1.24.2\n")}, api.state.Commits())
}

func TestGitlabAPIVersionIsStagedAsRejections(t *testing.T) {
	tests := []struct {
		name    string
		setup   func(*GitlabAPI, *gltest.TestClient)
		wantErr error
	}{
		{name: "no branch", setup: func(*GitlabAPI, *gltest.TestClient) {}, wantErr: ErrNoBranch},
		{
			name: "no package.json",
			setup: func(a *GitlabAPI, tc *gltest.TestClient) {
				a.state.branch = &workBranch{name: "develop"}
				tc.MockRepositoryFiles.EXPECT().GetFile(testProject.ID, "package.json", gomock.Any(), gomock.Any()).Return(nil, &gl.Response{}, gl.ErrNotFound)
			},
			wantErr: gl.ErrNotFound,
		},
		{
			name: "a package.json without a version",
			setup: func(a *GitlabAPI, tc *gltest.TestClient) {
				a.state.branch = &workBranch{name: "develop"}
				expectFile(tc, "package.json", "develop", `{"name": "web"}`)
			},
			wantErr: manifest.ErrNoVersion,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Arrange
			api, tc := newProjectAPI(t)
			tt.setup(api, tc)

			// Act
			_, err := api.NpmPackageVersionIsStagedAs(t.Context(), "1.2.0")

			// Assert
			require.ErrorIs(t, err, tt.wantErr)
			assert.Empty(t, api.state.Commits())
		})
	}
}
