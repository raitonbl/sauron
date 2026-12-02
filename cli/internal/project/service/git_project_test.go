package service

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"

	execmodel "github.com/raitonbl/sauron/cli/internal/execution/model"
	execservice "github.com/raitonbl/sauron/cli/internal/execution/service"
	"github.com/raitonbl/sauron/cli/internal/project/model"
	"github.com/raitonbl/sauron/cli/internal/project/service/git"
	gitmock "github.com/raitonbl/sauron/cli/internal/project/service/git/mock"
)

const (
	commitA = "aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa"
	commitB = "bbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbb"
)

var errGitFailed = fmt.Errorf("%w: fatal: repository not found", git.ErrGit)

// A mock Run that writes files under the folder its argument at index names, as a clone or a checkout would.
func writesUnder(t *testing.T, index int, files map[string]string) func(mock.Arguments) {
	return func(args mock.Arguments) {
		writeFiles(t, args.String(index), files)
	}
}

func hiddenIn(dir string) any {
	return mock.MatchedBy(func(path string) bool {
		return filepath.Dir(path) == dir && strings.HasPrefix(filepath.Base(path), ".")
	})
}

func TestProjectServiceAdd(t *testing.T) {
	// Arrange
	home, projects := newHome(t)
	s, j := newJournaledService(t, home, nil)
	addedAt := time.Date(2026, 12, 2, 10, 0, 0, 0, time.UTC)
	s.now = func() time.Time { return addedAt }
	client := gitOf(s)
	client.On("Clone", mock.Anything, "https://example.com/r.git", hiddenIn(projects)).
		Run(writesUnder(t, 2, map[string]string{".git/HEAD": "ref: refs/heads/main\n"})).Return(nil)
	client.On("Fetch", mock.Anything, hiddenIn(projects), "v1").Return(commitA, nil)
	client.On("ListFiles", mock.Anything, hiddenIn(projects), commitA).Return([]string{"README.md", "features/index.yaml", "features/a.feature"}, nil)
	client.On("Reset", mock.Anything, hiddenIn(projects), commitA).
		Run(writesUnder(t, 1, map[string]string{"features/index.yaml": "description: from the index\n", "features/a.feature": "Feature: A\n"})).Return(nil)
	req := AddRequest{URI: "https://example.com/r.git", Ref: "v1", SubPath: "features", Name: "ci", Description: "typed", Tags: []string{"smoke"}}

	// Act
	got, err := s.Add(t.Context(), req)

	// Assert
	require.NoError(t, err)
	clone := filepath.Join(projects, "ci")
	assert.Equal(t, model.Summary{
		Project: execmodel.Project{
			Name: "ci", Kind: execmodel.ProjectKindGit, Path: clone, URI: req.URI, Ref: "v1", SubPath: "features",
			Description: "typed", Tags: []string{"smoke"}, IndexFile: "index.yaml",
		},
		NumberOfFeatures: 1,
		AddedAt:          addedAt,
	}, got)
	marker, err := git.ReadMarker(clone)
	require.NoError(t, err)
	assert.Equal(t, git.Marker{URI: req.URI, Ref: "v1", SubPath: "features", Description: "typed", Tags: []string{"smoke"}, AddedAt: addedAt}, marker)
	entries, err := os.ReadDir(projects)
	require.NoError(t, err)
	require.Len(t, entries, 1, "no hidden folder is left")
	require.Len(t, j.events, 2)
	assert.True(t, strings.HasPrefix(j.events[0], "lock ."), "the marker is written under the hidden clone's lock: %v", j.events)
	client.AssertExpectations(t)
}

func TestProjectServiceAddRefuses(t *testing.T) {
	tests := []struct {
		name    string
		arrange func(t *testing.T, client *gitmock.MockBasedClient, projects string)
		wantErr error
		wantDir bool
	}{
		{
			name: "a taken name",
			arrange: func(t *testing.T, _ *gitmock.MockBasedClient, projects string) {
				writeFiles(t, projects, map[string]string{"ci/index.yaml": "description: mine\n"})
			},
			wantErr: ErrNameTaken,
			wantDir: true,
		},
		{
			name: "a clone git refuses",
			arrange: func(_ *testing.T, client *gitmock.MockBasedClient, projects string) {
				client.On("Clone", mock.Anything, "u", hiddenIn(projects)).Return(errGitFailed)
			},
			wantErr: git.ErrGit,
		},
		{
			name: "a ref the remote does not have",
			arrange: func(_ *testing.T, client *gitmock.MockBasedClient, projects string) {
				client.On("Clone", mock.Anything, "u", hiddenIn(projects)).Return(nil)
				client.On("Fetch", mock.Anything, hiddenIn(projects), "main").Return("", errGitFailed)
			},
			wantErr: git.ErrGit,
		},
		{
			name: "a sub-path that is not a folder at the ref",
			arrange: func(_ *testing.T, client *gitmock.MockBasedClient, projects string) {
				client.On("Clone", mock.Anything, "u", hiddenIn(projects)).Return(nil)
				client.On("Fetch", mock.Anything, hiddenIn(projects), "main").Return(commitA, nil)
				client.On("ListFiles", mock.Anything, hiddenIn(projects), commitA).Return([]string{"features.feature", "other/a.feature"}, nil)
			},
			wantErr: ErrSubPathNotFound,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Arrange
			home, projects := newHome(t)
			s, _ := newJournaledService(t, home, nil)
			tt.arrange(t, gitOf(s), projects)

			// Act
			_, err := s.Add(t.Context(), AddRequest{URI: "u", Ref: "main", SubPath: "features", Name: "ci"})

			// Assert
			assert.ErrorIs(t, err, tt.wantErr)
			entries, readErr := os.ReadDir(projects)
			require.NoError(t, readErr)
			if tt.wantDir {
				require.Len(t, entries, 1)
				assert.FileExists(t, filepath.Join(projects, "ci", "index.yaml"), "a taken folder is left as it is")
			} else {
				assert.Empty(t, entries, "a failed add removes the reserved name and the hidden clone")
			}
			gitOf(s).AssertExpectations(t)
		})
	}
}

func TestProjectServiceAddMakesTheProjectsFolder(t *testing.T) {
	// Arrange
	home := t.TempDir()
	s, _ := newJournaledService(t, home, nil)
	projects := filepath.Join(home, "projects")
	gitOf(s).On("Clone", mock.Anything, "u", hiddenIn(projects)).Return(errGitFailed)

	// Act
	_, err := s.Add(t.Context(), AddRequest{URI: "u", Ref: "main", Name: "ci"})

	// Assert
	assert.ErrorIs(t, err, git.ErrGit)
	assert.DirExists(t, projects)
}

func TestProjectServiceUpdateRef(t *testing.T) {
	// Arrange
	home := arrangeProjects(t)
	s, j := newJournaledService(t, home, nil)
	clone := filepath.Join(home, "projects", "gamma")
	client := gitOf(s)
	client.On("Fetch", mock.Anything, clone, "v2").Run(func(mock.Arguments) { j.add("fetch") }).Return(commitB, nil)
	client.On("ListFiles", mock.Anything, clone, commitB).Return([]string{"features/g.feature"}, nil)
	client.On("Reset", mock.Anything, clone, commitB).Run(func(mock.Arguments) { j.add("reset") }).Return(nil)

	// Act
	got, err := s.UpdateRef(t.Context(), "gamma", "v2")

	// Assert
	require.NoError(t, err)
	assert.Equal(t, "v2", got.Ref)
	marker, err := git.ReadMarker(clone)
	require.NoError(t, err)
	assert.Equal(t, "v2", marker.Ref)
	assert.Equal(t, "from the marker", marker.Description, "the rest of the marker is kept")
	assert.Equal(t, []string{"lock gamma", "fetch", "reset", "unlock gamma"}, j.events)
}

func TestProjectServiceUpdateRefRefuses(t *testing.T) {
	tests := []struct {
		name    string
		project string
		arrange func(client *gitmock.MockBasedClient, clone string)
		wantErr error
	}{
		{name: "a local project", project: "alpha", wantErr: ErrNotGit},
		{name: "an unknown project", project: "missing", wantErr: execservice.ErrProjectNotFound},
		{
			name: "a ref the remote does not have", project: "gamma", wantErr: git.ErrGit,
			arrange: func(client *gitmock.MockBasedClient, clone string) {
				client.On("Fetch", mock.Anything, clone, "v2").Return("", errGitFailed)
			},
		},
		{
			name: "a ref without the sub-path", project: "gamma", wantErr: ErrSubPathNotFound,
			arrange: func(client *gitmock.MockBasedClient, clone string) {
				client.On("Fetch", mock.Anything, clone, "v2").Return(commitB, nil)
				client.On("ListFiles", mock.Anything, clone, commitB).Return([]string{"other/g.feature"}, nil)
			},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Arrange
			home := arrangeProjects(t)
			s, _ := newJournaledService(t, home, nil)
			clone := filepath.Join(home, "projects", tt.project)
			if tt.arrange != nil {
				tt.arrange(gitOf(s), clone)
			}

			// Act
			_, err := s.UpdateRef(t.Context(), tt.project, "v2")

			// Assert
			assert.ErrorIs(t, err, tt.wantErr)
			if tt.project == "gamma" {
				marker, readErr := git.ReadMarker(clone)
				require.NoError(t, readErr)
				assert.Equal(t, "main", marker.Ref, "a failed update keeps the old ref")
			}
			gitOf(s).AssertExpectations(t)
		})
	}
}

func TestProjectServiceFetch(t *testing.T) {
	tests := []struct {
		name       string
		project    string
		arrange    func(client *gitmock.MockBasedClient, j *journal, clone string)
		want       string
		wantEvents []string
		wantErr    error
	}{
		{
			name: "a Git project: fetched and reset to its ref under the lock", project: "gamma", want: commitA,
			arrange: func(client *gitmock.MockBasedClient, j *journal, clone string) {
				client.On("Fetch", mock.Anything, clone, "main").Run(func(mock.Arguments) { j.add("fetch") }).Return(commitA, nil)
				client.On("ListFiles", mock.Anything, clone, commitA).Return([]string{"features/g.feature"}, nil)
				client.On("Reset", mock.Anything, clone, commitA).Run(func(mock.Arguments) { j.add("reset") }).Return(nil)
			},
			wantEvents: []string{"lock gamma", "fetch", "reset", "unlock gamma"},
		},
		{
			name: "a fetch git refuses", project: "gamma", wantErr: git.ErrGit,
			arrange: func(client *gitmock.MockBasedClient, _ *journal, clone string) {
				client.On("Fetch", mock.Anything, clone, "main").Return("", errGitFailed)
			},
			wantEvents: []string{"lock gamma", "unlock gamma"},
		},
		{
			name: "a ref that no longer holds the sub-path: not reset", project: "gamma", wantErr: ErrSubPathNotFound,
			arrange: func(client *gitmock.MockBasedClient, j *journal, clone string) {
				client.On("Fetch", mock.Anything, clone, "main").Run(func(mock.Arguments) { j.add("fetch") }).Return(commitB, nil)
				client.On("ListFiles", mock.Anything, clone, commitB).Return([]string{"other/g.feature"}, nil)
			},
			wantEvents: []string{"lock gamma", "fetch", "unlock gamma"},
		},
		{name: "a local project: nothing to fetch", project: "alpha"},
		{name: "a clone the user made is local, never fetched", project: "plain"},
		{name: "an unknown project", project: "missing", wantErr: execservice.ErrProjectNotFound},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Arrange
			home := arrangeProjects(t)
			s, j := newJournaledService(t, home, nil)
			if tt.arrange != nil {
				tt.arrange(gitOf(s), j, filepath.Join(home, "projects", tt.project))
			}

			// Act
			got, err := s.Fetch(t.Context(), tt.project)

			// Assert
			if tt.wantErr != nil {
				assert.ErrorIs(t, err, tt.wantErr)
			} else {
				require.NoError(t, err)
			}
			assert.Equal(t, tt.want, got)
			assert.Equal(t, tt.wantEvents, j.events)
			gitOf(s).AssertExpectations(t)
		})
	}
}

func TestProjectServiceBrowse(t *testing.T) {
	// Arrange
	s := newTestService(t, t.TempDir(), nil)
	client := gitOf(s)
	var cloned string
	client.On("Clone", mock.Anything, "u", mock.Anything).Run(func(args mock.Arguments) { cloned = args.String(2) }).Return(nil)
	client.On("Fetch", mock.Anything, mock.Anything, "v1").Return(commitA, nil)
	client.On("ListFiles", mock.Anything, mock.Anything, commitA).Return([]string{
		"README.md", "a.feature",
		"features/index.yaml", "features/b.feature", "features/c.feature", "features/deep/x.txt",
		"other/index.yaml", "other/index.json",
		"broken/index.yaml",
	}, nil)
	client.On("Show", mock.Anything, mock.Anything, commitA, "features/index.yaml").Return([]byte("name: F\ndescription: features\ntags: [smoke]\n"), nil)
	client.On("Show", mock.Anything, mock.Anything, commitA, "broken/index.yaml").Return([]byte("tags: [unclosed"), nil)

	// Act
	got, err := s.Browse(t.Context(), "u", "v1")

	// Assert
	require.NoError(t, err)
	assert.Equal(t, model.Tree{Commit: commitA, Folders: []model.Folder{
		{Path: "", NumberOfFeatures: 1},
		{Path: "broken", Index: true},
		{Path: "features", NumberOfFeatures: 2, Index: true, Name: "F", Description: "features", Tags: []string{"smoke"}},
		{Path: "features/deep"},
		{Path: "other", Index: true},
	}}, got)
	assert.NoDirExists(t, cloned, "the temporary clone is removed")
	client.AssertExpectations(t)
}

func TestProjectServiceBrowseRemovesTheCloneWhenGitFails(t *testing.T) {
	// Arrange
	s := newTestService(t, t.TempDir(), nil)
	var cloned string
	gitOf(s).On("Clone", mock.Anything, "u", mock.Anything).Run(func(args mock.Arguments) { cloned = args.String(2) }).Return(errGitFailed)

	// Act
	_, err := s.Browse(t.Context(), "u", "main")

	// Assert
	assert.ErrorIs(t, err, git.ErrGit)
	assert.NotEmpty(t, cloned)
	assert.NoDirExists(t, cloned)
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

func TestProjectServiceCheckoutGitProject(t *testing.T) {
	tests := []struct {
		name       string
		commit     string
		arrange    func(client *gitmock.MockBasedClient, j *journal, clone string)
		wantErr    error
		wantEvents []string
	}{
		{
			name: "a worktree at the commit, made under the lock", commit: commitB,
			wantEvents: []string{"lock gamma", "worktree", "unlock gamma"},
		},
		{
			name: "at HEAD when no commit is given",
			arrange: func(client *gitmock.MockBasedClient, _ *journal, clone string) {
				client.On("Head", mock.Anything, clone).Return(commitB, nil)
			},
			wantEvents: []string{"lock gamma", "worktree", "unlock gamma"},
		},
		{
			name: "a worktree git refuses", commit: commitB, wantErr: git.ErrGit,
			arrange: func(client *gitmock.MockBasedClient, _ *journal, clone string) {
				client.On("AddWorktree", mock.Anything, clone, mock.Anything, commitB).Return(errGitFailed)
			},
			wantEvents: []string{"lock gamma", "unlock gamma"},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Arrange
			home := arrangeProjects(t)
			s, j := newJournaledService(t, home, nil)
			clone := filepath.Join(home, "projects", "gamma")
			dir := t.TempDir()
			client := gitOf(s)
			if tt.arrange != nil {
				tt.arrange(client, j, clone)
			}
			client.On("AddWorktree", mock.Anything, clone, filepath.Join(dir, "worktree"), commitB).
				Run(func(args mock.Arguments) {
					j.add("worktree")
					writeFiles(t, args.String(2), map[string]string{"features/index.yaml": "description: at B\n", "features/w.feature": "Feature: W\n"})
				}).Return(nil).Maybe()

			// Act
			src, err := s.Checkout(t.Context(), "gamma", tt.commit, dir)

			// Assert
			assert.Equal(t, tt.wantEvents, j.events)
			if tt.wantErr != nil {
				assert.ErrorIs(t, err, tt.wantErr)
				assert.Nil(t, src)
				return
			}
			require.NoError(t, err)
			assert.Equal(t, commitB, src.Commit)
			assert.Equal(t, "from the marker", src.Description, "the marker still wins")
			data, err := src.Root.ReadFile("w.feature")
			require.NoError(t, err)
			assert.Equal(t, "Feature: W\n", string(data), "read from the worktree's sub-path")
			require.NoError(t, src.Close())
			assert.DirExists(t, filepath.Join(dir, "worktree"), "the worktree outlives Close")
		})
	}
}

func TestProjectServiceReadFileOfGitProject(t *testing.T) {
	tests := []struct {
		name    string
		commit  string
		want    string
		wantErr error
	}{
		{name: "at the commit the clone is at", commit: commitA, want: "Feature: G\n"},
		{name: "at a commit the clone moved from", commit: commitB, wantErr: execservice.ErrCommitChanged},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Arrange
			home := arrangeProjects(t)
			s, _ := newJournaledService(t, home, nil)
			gitOf(s).On("Head", mock.Anything, filepath.Join(home, "projects", "gamma")).Return(commitA, nil)

			// Act
			got, err := s.ReadFile(t.Context(), "gamma", tt.commit, "g.feature")

			// Assert
			if tt.wantErr != nil {
				assert.ErrorIs(t, err, tt.wantErr)
				return
			}
			require.NoError(t, err)
			assert.Equal(t, tt.want, string(got))
		})
	}
}

func TestProjectServiceGetReportsAddedAt(t *testing.T) {
	// Arrange
	home, projects := newHome(t)
	writeFiles(t, projects, map[string]string{"ci/.git/sauron.json": `{"uri":"u","ref":"main","addedAt":"2026-12-02T10:00:00Z"}`})
	s := newTestService(t, home, nil)

	// Act
	got, err := s.Get(t.Context(), "ci")

	// Assert
	require.NoError(t, err)
	assert.Equal(t, time.Date(2026, 12, 2, 10, 0, 0, 0, time.UTC), got.AddedAt)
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
			client.On("Clone", mock.Anything, tt.uri, mock.Anything).Run(func(args mock.Arguments) { cloned = args.String(2) }).Return(nil)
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
	gitOf(s).On("Clone", mock.Anything, "u", mock.Anything).Run(func(args mock.Arguments) { cloned = args.String(2) }).Return(nil)
	gitOf(s).On("Fetch", mock.Anything, mock.Anything, "main").Return("", errGitFailed)

	// Act
	src, err := s.openGit(t.Context(), "u", "", "")

	// Assert
	assert.ErrorIs(t, err, git.ErrGit)
	assert.Nil(t, src)
	assert.NoDirExists(t, cloned)
}
