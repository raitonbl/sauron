package service

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"

	"github.com/raitonbl/sauron/cli/internal/app/config"
	execmodel "github.com/raitonbl/sauron/cli/internal/execution/model"
	execservice "github.com/raitonbl/sauron/cli/internal/execution/service"
	"github.com/raitonbl/sauron/cli/internal/project/service/git"
)

func TestProjectServiceOpenAndCheckoutReadALocalProjectInPlace(t *testing.T) {
	opens := map[string]func(s *projectService, name string) (*execservice.ProjectSource, error){
		"Open": func(s *projectService, name string) (*execservice.ProjectSource, error) {
			return s.Open(t.Context(), name, "")
		},
		"Checkout": func(s *projectService, name string) (*execservice.ProjectSource, error) {
			return s.Checkout(t.Context(), name, "", t.TempDir())
		},
	}
	for method, open := range opens {
		t.Run(method, func(t *testing.T) {
			// Arrange
			home := arrangeProjects(t)
			s := newTestService(t, home, nil)

			// Act
			src, err := open(s, "alpha")

			// Assert
			require.NoError(t, err)
			assert.Equal(t, "alpha", src.Name)
			assert.Equal(t, execmodel.ProjectKindLocal, src.Kind)
			assert.Equal(t, filepath.Join(home, "projects", "alpha"), src.Path)
			assert.Equal(t, "the alpha project", src.Description)
			data, err := src.Root.ReadFile("a.feature")
			require.NoError(t, err)
			assert.Equal(t, "Feature: A\n", string(data))
			_, err = src.Root.ReadFile("../beta/e.feature")
			assert.Error(t, err, "the root cannot be left")
			require.NoError(t, src.Close())
			_, err = src.Root.Stat(".")
			assert.Error(t, err, "Close closes the root")
		})
	}
}

func TestProjectServiceOpenRefuses(t *testing.T) {
	tests := []struct {
		name    string
		project string
		wantErr error
	}{
		{name: "an unknown project", project: "missing", wantErr: execservice.ErrProjectNotFound},
		{name: "a folder without an index", project: "nofile", wantErr: execservice.ErrProjectNotFound},
		{name: "a path", project: "../projects/alpha", wantErr: execservice.ErrProjectNotFound},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Arrange
			s := newTestService(t, arrangeProjects(t), nil)

			// Act
			opened, errOpen := s.Open(t.Context(), tt.project, "")
			checkedOut, errCheckout := s.Checkout(t.Context(), tt.project, "", t.TempDir())

			// Assert
			assert.ErrorIs(t, errOpen, tt.wantErr)
			assert.ErrorIs(t, errCheckout, tt.wantErr)
			assert.Nil(t, opened)
			assert.Nil(t, checkedOut)
		})
	}
}

func TestOpenLocal(t *testing.T) {
	tests := []struct {
		name  string
		files map[string]string
		path  string
		check func(t *testing.T, dir string, src *execservice.ProjectSource)
	}{
		{
			name:  "a folder with no index",
			files: map[string]string{"suite/a.feature": "Feature: A\n"},
			path:  "suite",
			check: func(t *testing.T, dir string, src *execservice.ProjectSource) {
				assert.Equal(t, "suite", src.Name)
				assert.Equal(t, filepath.Join(dir, "suite"), src.Path)
				assert.Equal(t, execmodel.ProjectKindLocal, src.Kind)
				assert.Empty(t, src.IndexFile)
				assert.Nil(t, src.Problems)
			},
		},
		{
			name:  "a folder with an index and a values file",
			files: map[string]string{"suite/a.feature": "Feature: A\n", "suite/index.yaml": "description: d\n", "suite/values.yaml": "k: v\n"},
			path:  "suite",
			check: func(t *testing.T, _ string, src *execservice.ProjectSource) {
				assert.Equal(t, "index.yaml", src.IndexFile)
				assert.Equal(t, "values.yaml", src.ValuesFile)
			},
		},
		{
			name:  "a feature file: its folder, with no name and no index read",
			files: map[string]string{"suite/a.feature": "Feature: A\n", "suite/index.yaml": "description: d\n"},
			path:  "suite/a.feature",
			check: func(t *testing.T, dir string, src *execservice.ProjectSource) {
				assert.Empty(t, src.Name)
				assert.Equal(t, filepath.Join(dir, "suite"), src.Path)
				assert.Empty(t, src.IndexFile)
				_, err := src.Root.Stat("a.feature")
				assert.NoError(t, err)
			},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Arrange
			dir := t.TempDir()
			writeFiles(t, dir, tt.files)

			// Act
			src, err := OpenLocal(filepath.Join(dir, filepath.FromSlash(tt.path)), config.Configuration{})

			// Assert
			require.NoError(t, err)
			t.Cleanup(func() { _ = src.Close() })
			tt.check(t, dir, src)
		})
	}
}

func TestOpenLocalRefuses(t *testing.T) {
	// Arrange
	dir := t.TempDir()

	// Act
	src, err := OpenLocal(filepath.Join(dir, "missing"), config.Configuration{})

	// Assert
	assert.ErrorIs(t, err, os.ErrNotExist)
	assert.Nil(t, src)
}

func TestProjectServiceOpenGitProject(t *testing.T) {
	tests := []struct {
		name    string
		commit  string
		head    string
		headErr error
		wantErr error
	}{
		{name: "at its current HEAD", head: commitA},
		{name: "at the commit the clone is at", commit: commitA, head: commitA},
		{name: "at a commit the clone moved from", commit: commitB, head: commitA, wantErr: execservice.ErrCommitChanged},
		{name: "a HEAD git cannot read", headErr: errGitFailed, wantErr: git.ErrGit},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Arrange
			home := arrangeProjects(t)
			s, j := newJournaledService(t, home, nil)
			clone := filepath.Join(home, "projects", "gamma")
			gitOf(s).On("Head", mock.Anything, clone).Run(func(mock.Arguments) { j.add("head") }).Return(tt.head, tt.headErr)

			// Act
			src, err := s.Open(t.Context(), "gamma", tt.commit)

			// Assert
			assert.Equal(t, []string{"lock gamma", "head", "unlock gamma"}, j.events, "the lock covers only Open's own reads")
			if tt.wantErr != nil {
				assert.ErrorIs(t, err, tt.wantErr)
				assert.Nil(t, src)
				return
			}
			require.NoError(t, err)
			t.Cleanup(func() { _ = src.Close() })
			assert.Equal(t, commitA, src.Commit)
			assert.Equal(t, execmodel.ProjectKindGit, src.Kind)
			assert.Equal(t, "from the marker", src.Description)
			data, err := src.Root.ReadFile("g.feature")
			require.NoError(t, err)
			assert.Equal(t, "Feature: G\n", string(data), "the root is the sub-path")
		})
	}
}

func TestProjectServiceOpenGitProjectRefusesASubPathLinkLeadingOut(t *testing.T) {
	// Arrange
	home, projects := newHome(t)
	outside := t.TempDir()
	writeFiles(t, projects, map[string]string{"esc/.git/sauron.json": `{"uri":"u","ref":"main","subPath":"features"}`})
	require.NoError(t, os.Symlink(outside, filepath.Join(projects, "esc", "features")))
	s, _ := newJournaledService(t, home, nil)
	gitOf(s).On("Head", mock.Anything, mock.Anything).Return(commitA, nil).Maybe()

	// Act
	src, err := s.Open(t.Context(), "esc", "")

	// Assert
	assert.Error(t, err)
	assert.Nil(t, src)
}

func TestOpenGitReusesAnAddedProject(t *testing.T) {
	tests := []struct {
		name    string
		ref     string
		wantRef string
	}{
		{name: "at the project's ref", wantRef: "main"},
		{name: "at the ref given", ref: "v9", wantRef: "v9"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Arrange
			home := arrangeProjects(t)
			s, j := newJournaledService(t, home, nil)
			clone := filepath.Join(home, "projects", "gamma")
			client := gitOf(s)
			var worktree string
			client.On("Fetch", mock.Anything, clone, tt.wantRef).Run(func(mock.Arguments) { j.add("fetch") }).Return(commitB, nil)
			client.On("AddWorktree", mock.Anything, clone, mock.Anything, commitB).Run(func(args mock.Arguments) {
				j.add("worktree")
				worktree = args.String(2)
				writeFiles(t, worktree, map[string]string{"features/w.feature": "Feature: W\n"})
			}).Return(nil)
			client.On("RemoveWorktree", mock.Anything, clone, mock.Anything).Run(func(args mock.Arguments) {
				j.add("remove worktree")
				assert.Equal(t, worktree, args.String(2))
			}).Return(nil)

			// Act
			src, err := s.openGit(t.Context(), "https://example.com/r.git", tt.ref, "features")

			// Assert
			require.NoError(t, err)
			assert.Equal(t, "gamma", src.Name)
			assert.Equal(t, execmodel.ProjectKindGit, src.Kind)
			assert.Equal(t, commitB, src.Commit)
			assert.Equal(t, tt.wantRef, src.Ref)
			data, err := src.Root.ReadFile("w.feature")
			require.NoError(t, err)
			assert.Equal(t, "Feature: W\n", string(data))
			require.NoError(t, src.Close())
			assert.NoDirExists(t, worktree, "release removes the worktree's folder")
			assert.Equal(t, []string{"lock gamma", "fetch", "worktree", "unlock gamma", "lock gamma", "remove worktree", "unlock gamma"}, j.events, "fetched with no reset")
			client.AssertExpectations(t)
		})
	}
}

func TestOpenGitClonesWhatNoProjectAdded(t *testing.T) {
	tests := []struct {
		name     string
		uri      string
		ref      string
		subPath  string
		wantRef  string
		wantName string
	}{
		{name: "another sub-path of an added URI", uri: "https://example.com/r.git", subPath: "other/suite", wantRef: "main", wantName: "suite"},
		{name: "a URI no project has, at its root", uri: "git@example.com:group/app.git", ref: "v1", wantRef: "v1", wantName: "app"},
		{name: "a URI ending in a slash", uri: "https://example.com/group/tool/", wantRef: "main", wantName: "tool"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Arrange
			home := arrangeProjects(t)
			s := newTestService(t, home, nil)
			client := gitOf(s)
			var cloned string
			client.On("Clone", mock.Anything, tt.uri, mock.Anything, []git.CloneOption(nil)).Run(func(args mock.Arguments) { cloned = args.String(2) }).Return(nil)
			client.On("Fetch", mock.Anything, mock.Anything, tt.wantRef).Return(commitA, nil)
			client.On("Reset", mock.Anything, mock.Anything, commitA).
				Run(writesUnder(t, 1, map[string]string{filepath.Join(tt.subPath, "c.feature"): "Feature: C\n"})).Return(nil)

			// Act
			src, err := s.openGit(t.Context(), tt.uri, tt.ref, tt.subPath)

			// Assert
			require.NoError(t, err)
			assert.Equal(t, tt.wantName, src.Name)
			assert.Equal(t, tt.uri, src.URI)
			assert.Equal(t, tt.subPath, src.SubPath)
			assert.Equal(t, commitA, src.Commit)
			data, err := src.Root.ReadFile("c.feature")
			require.NoError(t, err)
			assert.Equal(t, "Feature: C\n", string(data))
			require.NoError(t, src.Close())
			assert.NoDirExists(t, cloned, "release removes the temporary clone")
			client.AssertExpectations(t)
		})
	}
}

func TestOpenGitRemovesTheCloneWhenGitFails(t *testing.T) {
	// Arrange
	s := newTestService(t, t.TempDir(), nil)
	var cloned string
	gitOf(s).On("Clone", mock.Anything, "u", mock.Anything, []git.CloneOption(nil)).Run(func(args mock.Arguments) { cloned = args.String(2) }).Return(nil)
	gitOf(s).On("Fetch", mock.Anything, mock.Anything, "main").Return("", errGitFailed)

	// Act
	src, err := s.openGit(t.Context(), "u", "", "")

	// Assert
	assert.ErrorIs(t, err, git.ErrGit)
	assert.Nil(t, src)
	assert.NoDirExists(t, cloned)
}
