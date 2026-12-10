package service

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"

	"github.com/raitonbl/sauron/cli/internal/app/config"
	execmodel "github.com/raitonbl/sauron/cli/internal/execution/model"
	execservice "github.com/raitonbl/sauron/cli/internal/execution/service"
	execmock "github.com/raitonbl/sauron/cli/internal/execution/service/mock"
	"github.com/raitonbl/sauron/cli/internal/project/model"
	"github.com/raitonbl/sauron/cli/internal/project/service/git"
	gitmock "github.com/raitonbl/sauron/cli/internal/project/service/git/mock"
)

const gitMarker = `{"uri":"https://example.com/r.git","ref":"main","subPath":"features","description":"from the marker","tags":["marker"]}`

func arrangeProjects(t *testing.T) (home string) {
	t.Helper()
	home, projects := newHome(t)
	writeFiles(t, projects, map[string]string{
		// local: YAML index, three feature files directly in it (a hidden one counts), one in a folder (counts), one two
		// folders down and one in a hidden folder (do not)
		"alpha/index.yaml":                   "name: Alpha\ndescription: the alpha project\ntags: [smoke, api]\n",
		"alpha/a.feature":                    "Feature: A\n",
		"alpha/b.feature":                    "Feature: B\n",
		"alpha/.c.feature":                   "Feature: C\n",
		"alpha/nested/d.feature":             "Feature: D\n",
		"alpha/nested/deep/e.feature":        "Feature: E\n",
		"alpha/.hidden/f.feature":            "Feature: F\n",
		"alpha/notes.txt":                    "notes",
		"alpha/values.yaml":                  "region: eu\n",
		"beta/index.json":                    `{"description":"the beta project"}`,
		"beta/e.feature":                     "Feature: E\n",
		"nofile/a.feature":                   "Feature: no index, so no project\n",
		".hidden/index.yaml":                 "description: hidden\n",
		"readme.txt":                         "not a folder",
		"plain/.git/HEAD":                    "ref: refs/heads/main\n",
		"plain/index.yaml":                   "description: a clone the user made\n",
		"gamma/.git/sauron.json":             gitMarker,
		"gamma/z.feature":                    "Feature: outside the sub-path\n",
		"gamma/features/index.yaml":          "description: from the index\ntags: [index]\n",
		"gamma/features/g.feature":           "Feature: G\n",
		"delta/.git/sauron.json":             `{"uri":"git@example.com:r.git","ref":"v1"}`,
		"delta/index.yaml":                   "description: delta from the index\ntags: [d]\n",
		"delta/h.feature":                    "Feature: H\n",
		"delta/features-in-folder/x.feature": "Feature: X\n",
	})
	return home
}

func TestProjectServiceList(t *testing.T) {
	// Arrange
	home := arrangeProjects(t)
	s := newTestService(t, home, nil)
	projects := filepath.Join(home, "projects")
	want := []execmodel.Project{
		{Name: "alpha", Kind: execmodel.ProjectKindLocal, Path: filepath.Join(projects, "alpha"), Description: "the alpha project", Tags: []string{"smoke", "api"}, IndexFile: "index.yaml", ValuesFile: "values.yaml", Values: map[string]string{"region": "eu"}},
		{Name: "beta", Kind: execmodel.ProjectKindLocal, Path: filepath.Join(projects, "beta"), Description: "the beta project", IndexFile: "index.json"},
		{Name: "delta", Kind: execmodel.ProjectKindGit, Path: filepath.Join(projects, "delta"), URI: "git@example.com:r.git", Ref: "v1", Description: "delta from the index", Tags: []string{"d"}, IndexFile: "index.yaml"},
		{Name: "gamma", Kind: execmodel.ProjectKindGit, Path: filepath.Join(projects, "gamma"), URI: "https://example.com/r.git", Ref: "main", SubPath: "features", Description: "from the marker", Tags: []string{"marker"}, IndexFile: "index.yaml"},
		{Name: "plain", Kind: execmodel.ProjectKindLocal, Path: filepath.Join(projects, "plain"), Description: "a clone the user made", IndexFile: "index.yaml"},
	}
	features := map[string]int{"alpha": 4, "beta": 1, "delta": 2, "gamma": 1, "plain": 0}

	// Act
	got, err := s.List(t.Context())

	// Assert
	require.NoError(t, err)
	require.Len(t, got, len(want))
	for i, w := range want {
		assert.Equal(t, w, got[i].Project, w.Name)
		assert.Equal(t, features[w.Name], got[i].NumberOfFeatures, w.Name)
	}
}

func TestProjectServiceListWithoutProjectsFolder(t *testing.T) {
	// Arrange
	s := newTestService(t, t.TempDir(), nil)

	// Act
	got, err := s.List(t.Context())

	// Assert
	require.NoError(t, err)
	assert.Empty(t, got)
}

func TestProjectServiceListCancelled(t *testing.T) {
	// Arrange
	s := newTestService(t, arrangeProjects(t), nil)
	ctx, cancel := context.WithCancel(t.Context())
	cancel()

	// Act
	_, err := s.List(ctx)

	// Assert
	assert.ErrorIs(t, err, ctx.Err())
}

func TestProjectServiceGet(t *testing.T) {
	changed := func(paths []string, err error) func(*gitmock.MockBasedClient, string) {
		return func(g *gitmock.MockBasedClient, home string) {
			g.On("Changed", mock.Anything, filepath.Join(home, "projects", "gamma")).Return(paths, err).Once()
		}
	}
	tests := []struct {
		name        string
		project     string
		setup       func(g *gitmock.MockBasedClient, home string)
		want        string
		wantChanged bool
		wantErr     error
	}{
		{name: "a local project", project: "alpha", want: "the alpha project"},
		{name: "a Git project, its marker wins", project: "gamma", setup: changed(nil, nil), want: "from the marker"},
		{
			name: "a Git project whose sub-path holds a changed preset file", project: "gamma", want: "from the marker", wantChanged: true,
			setup: changed([]string{"features/g.feature", "features/staging.preset.yaml"}, nil),
		},
		{
			name: "a Git project with preset files changed outside its sub-path only", project: "gamma", want: "from the marker",
			setup: changed([]string{"staging.preset.yaml", "features/deep/a.preset.json", "features/x.preset.txt"}, nil),
		},
		{name: "a Git project git cannot compare is unchanged", project: "gamma", setup: changed(nil, errGitFailed), want: "from the marker"},
		{name: "a folder with no index", project: "nofile", wantErr: execservice.ErrProjectNotFound},
		{name: "a hidden folder", project: ".hidden", wantErr: execservice.ErrProjectNotFound},
		{name: "a file", project: "readme.txt", wantErr: execservice.ErrProjectNotFound},
		{name: "missing", project: "missing", wantErr: execservice.ErrProjectNotFound},
		{name: "empty", project: "", wantErr: execservice.ErrProjectNotFound},
		{name: "a path", project: "alpha/nested", wantErr: execservice.ErrProjectNotFound},
		{name: "a parent", project: "..", wantErr: execservice.ErrProjectNotFound},
		{name: "this folder", project: ".", wantErr: execservice.ErrProjectNotFound},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Arrange
			home := arrangeProjects(t)
			s := newTestService(t, home, nil)
			if tt.setup != nil {
				tt.setup(gitOf(s), home)
			}

			// Act
			got, err := s.Get(t.Context(), tt.project)

			// Assert
			gitOf(s).AssertExpectations(t)
			if tt.wantErr != nil {
				assert.ErrorIs(t, err, tt.wantErr)
				return
			}
			require.NoError(t, err)
			assert.Equal(t, tt.project, got.Name)
			assert.Equal(t, tt.want, got.Description)
			assert.Equal(t, tt.wantChanged, got.PresetsChanged)
		})
	}
}

func TestProjectServiceReadsEveryProblemIntoTheProject(t *testing.T) {
	tests := []struct {
		name  string
		files map[string]string
		check func(t *testing.T, p execmodel.Project)
	}{
		{
			name:  "an index that does not decode",
			files: map[string]string{"p/index.yaml": "tags: [unclosed"},
			check: func(t *testing.T, p execmodel.Project) {
				assert.ErrorAs(t, p.Problems["index.yaml"], new(*config.SyntaxError))
				assert.Empty(t, p.Description)
			},
		},
		{
			name:  "both index files",
			files: map[string]string{"p/index.yaml": "description: a\n", "p/index.json": "{}"},
			check: func(t *testing.T, p execmodel.Project) {
				assert.Equal(t, "index.yaml", p.IndexFile)
				assert.ErrorContains(t, p.Problems["index.yaml"], "index.json both exist")
			},
		},
		{
			name:  "a values file that does not decode",
			files: map[string]string{"p/index.yaml": "description: a\n", "p/values.json": "[1"},
			check: func(t *testing.T, p execmodel.Project) {
				assert.Equal(t, "values.json", p.ValuesFile)
				assert.Contains(t, p.Problems, "values.json")
				assert.Equal(t, "a", p.Description)
			},
		},
		{
			name:  "an index over 1 MiB",
			files: map[string]string{"p/index.yaml": strings.Repeat("a", 1<<20+1)},
			check: func(t *testing.T, p execmodel.Project) {
				assert.ErrorIs(t, p.Problems["index.yaml"], ErrFileTooLarge)
			},
		},
		{
			name: "the presets, each problem under its file",
			files: map[string]string{
				"p/index.yaml": "description: a\n", "p/dev.preset.yaml": "env: dev\n", "p/qa.preset.yaml": "env: qa\n",
				"p/qa.preset.json": "{}", "p/Prod.preset.yaml": "env: prod\n", "p/bad.preset.yaml": "[1",
			},
			check: func(t *testing.T, p execmodel.Project) {
				assert.Equal(t, map[string]execmodel.Preset{"dev": {File: "dev.preset.yaml", Values: map[string]string{"env": "dev"}}}, p.Presets)
				assert.ErrorContains(t, p.Problems["qa.preset.json"], "qa.preset.json and qa.preset.yaml both exist")
				assert.ErrorContains(t, p.Problems["Prod.preset.yaml"], "lowercase letters, digits, underscores and dashes only, not starting with a dash")
				assert.ErrorAs(t, p.Problems["bad.preset.yaml"], new(*config.SyntaxError))
				assert.Len(t, p.Problems, 3)
			},
		},
		{
			name:  "no problem",
			files: map[string]string{"p/index.yaml": "description: a\n", "p/values.yaml": "k: v\n"},
			check: func(t *testing.T, p execmodel.Project) {
				assert.Nil(t, p.Problems)
				assert.Equal(t, map[string]string{"k": "v"}, p.Values)
			},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Arrange
			home, projects := newHome(t)
			writeFiles(t, projects, tt.files)
			s := newTestService(t, home, nil)

			// Act
			got, err := s.Get(t.Context(), "p")

			// Assert
			require.NoError(t, err)
			tt.check(t, got.Project)
		})
	}
}

func TestProjectServiceRefusesWhatLeadsOutOfTheHome(t *testing.T) {
	// Arrange
	home, projects := newHome(t)
	outside := t.TempDir()
	writeFiles(t, outside, map[string]string{"out/index.yaml": "description: outside\n", "secret.yaml": "description: stolen\n"})
	writeFiles(t, projects, map[string]string{"inside/e.feature": "Feature: E\n", "inside/index.yaml": "description: ok\n"})
	require.NoError(t, os.Symlink(filepath.Join(outside, "out"), filepath.Join(projects, "linked")))
	require.NoError(t, os.Remove(filepath.Join(projects, "inside", "index.yaml")))
	require.NoError(t, os.Symlink(filepath.Join(outside, "secret.yaml"), filepath.Join(projects, "inside", "index.yaml")))
	s := newTestService(t, home, nil)

	// Act
	_, errLinked := s.Get(t.Context(), "linked")
	got, errInside := s.Get(t.Context(), "inside")
	all, errList := s.List(t.Context())

	// Assert
	assert.ErrorIs(t, errLinked, execservice.ErrProjectNotFound)
	require.NoError(t, errInside)
	assert.Contains(t, got.Problems, "index.yaml", "an index that is a link out cannot be read")
	assert.Empty(t, got.Description)
	require.NoError(t, errList)
	require.Len(t, all, 1)
	assert.Equal(t, "inside", all[0].Name)
}

func TestProjectServiceRemove(t *testing.T) {
	tests := []struct {
		name     string
		project  string
		wantErr  error
		wantGone bool
	}{
		{name: "a local project", project: "alpha", wantGone: true},
		{name: "not a project", project: "nofile", wantErr: execservice.ErrProjectNotFound},
		{name: "a path", project: "../projects", wantErr: execservice.ErrProjectNotFound},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Arrange
			home := arrangeProjects(t)
			outside := t.TempDir()
			writeFiles(t, outside, map[string]string{"keep.txt": "mine"})
			require.NoError(t, os.Symlink(outside, filepath.Join(home, "projects", "alpha", "link")))
			executions := &runsThen{}
			if tt.wantErr == nil {
				executions.On("RemoveProject", tt.project).Return()
			}
			s := newTestService(t, home, executions)

			// Act
			err := s.Remove(t.Context(), tt.project)

			// Assert
			if tt.wantErr != nil {
				assert.ErrorIs(t, err, tt.wantErr)
			} else {
				require.NoError(t, err)
			}
			_, statErr := os.Stat(filepath.Join(home, "projects", tt.project))
			assert.Equal(t, tt.wantGone, os.IsNotExist(statErr))
			assert.FileExists(t, filepath.Join(outside, "keep.txt"), "a link out is removed, never followed")
			executions.AssertExpectations(t)
		})
	}
}

func TestProjectServiceRemoveRefusedWhileAnExecutionRuns(t *testing.T) {
	// Arrange
	home := arrangeProjects(t)
	executions := &execmock.MockBasedExecutionService{}
	executions.On("RemoveProject", "alpha", mock.Anything).Return(execservice.ErrProjectRunning)
	s := newTestService(t, home, executions)

	// Act
	err := s.Remove(t.Context(), "alpha")

	// Assert
	assert.ErrorIs(t, err, execservice.ErrProjectRunning)
	assert.DirExists(t, filepath.Join(home, "projects", "alpha"))
	executions.AssertExpectations(t)
}

func TestProjectServiceRemoveGitProjectUnderTheCloneLock(t *testing.T) {
	// Arrange
	home := arrangeProjects(t)
	executions := &runsThen{}
	executions.On("RemoveProject", "gamma").Return()
	s := newTestService(t, home, executions)
	var events []string
	s.lock = func(_ context.Context, dir string) (func() error, error) {
		events = append(events, "lock "+filepath.Base(dir))
		return func() error { events = append(events, "unlock"); return nil }, nil
	}

	// Act
	err := s.Remove(t.Context(), "gamma")

	// Assert
	require.NoError(t, err)
	assert.Equal(t, []string{"lock gamma", "unlock"}, events)
	assert.NoDirExists(t, filepath.Join(home, "projects", "gamma"))
}

func TestProjectServiceRemoveGitProjectKeepsItWhenTheLockFails(t *testing.T) {
	// Arrange
	home := arrangeProjects(t)
	executions := &runsThen{}
	executions.On("RemoveProject", "gamma").Return()
	s := newTestService(t, home, executions)
	errLock := errors.New("lock")
	s.lock = func(context.Context, string) (func() error, error) { return nil, errLock }

	// Act
	err := s.Remove(t.Context(), "gamma")

	// Assert
	assert.ErrorIs(t, err, errLock)
	assert.DirExists(t, filepath.Join(home, "projects", "gamma"))
}

func TestProjectServiceNameIsMatchedExactly(t *testing.T) {
	// Arrange: on a case-insensitive filesystem "ALPHA" would open the folder alpha, which the scheduler keys apart.
	home := arrangeProjects(t)
	s := newTestService(t, home, &runsThen{})

	// Act
	_, errGet := s.Get(t.Context(), "ALPHA")
	errRemove := s.Remove(t.Context(), "ALPHA")

	// Assert
	assert.ErrorIs(t, errGet, execservice.ErrProjectNotFound)
	assert.ErrorIs(t, errRemove, execservice.ErrProjectNotFound)
	assert.DirExists(t, filepath.Join(home, "projects", "alpha"))
}

// The first of two requests removes the folder while the second waits on the project's lock.
type removedFirst struct {
	runsThen
	folder string
}

func (r *removedFirst) RemoveProject(project string, then func() error) error {
	_ = os.RemoveAll(r.folder)
	return r.runsThen.RemoveProject(project, then)
}

func TestProjectServiceRemoveOfAProjectThatIsAlreadyGone(t *testing.T) {
	for _, project := range []string{"alpha", "gamma"} {
		t.Run(project, func(t *testing.T) {
			// Arrange
			home := arrangeProjects(t)
			executions := &removedFirst{folder: filepath.Join(home, "projects", project)}
			executions.On("RemoveProject", project).Return()
			s := newTestService(t, home, executions)
			s.lock = func(context.Context, string) (func() error, error) {
				return nil, fmt.Errorf("git: lock: %w", fs.ErrNotExist)
			}

			// Act
			err := s.Remove(t.Context(), project)

			// Assert
			assert.ErrorIs(t, err, execservice.ErrProjectNotFound)
		})
	}
}

func TestProjectServiceUnderLockOfAFolderRemovedWhileWaiting(t *testing.T) {
	// Arrange: a Fetch polling the old lock inode gets it after Remove deleted the clone.
	home := arrangeProjects(t)
	s := newTestService(t, home, &runsThen{})
	gamma := filepath.Join(home, "projects", "gamma")
	s.lock = func(context.Context, string) (func() error, error) {
		return func() error { return nil }, os.RemoveAll(gamma)
	}

	// Act
	_, err := s.Fetch(t.Context(), "gamma")

	// Assert
	assert.ErrorIs(t, err, execservice.ErrProjectNotFound)
}

func TestProjectServiceAdd(t *testing.T) {
	// Arrange
	home, projects := newHome(t)
	s, j := newJournaledService(t, home, nil)
	addedAt := time.Date(2026, 12, 2, 10, 0, 0, 0, time.UTC)
	s.now = func() time.Time { return addedAt }
	client := gitOf(s)
	client.On("Clone", mock.Anything, "https://example.com/r.git", hiddenIn(projects), []git.CloneOption(nil)).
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
				client.On("Clone", mock.Anything, "u", hiddenIn(projects), []git.CloneOption(nil)).Return(errGitFailed)
			},
			wantErr: git.ErrGit,
		},
		{
			name: "a ref the remote does not have",
			arrange: func(_ *testing.T, client *gitmock.MockBasedClient, projects string) {
				client.On("Clone", mock.Anything, "u", hiddenIn(projects), []git.CloneOption(nil)).Return(nil)
				client.On("Fetch", mock.Anything, hiddenIn(projects), "main").Return("", errGitFailed)
			},
			wantErr: git.ErrGit,
		},
		{
			name: "a sub-path that is not a folder at the ref",
			arrange: func(_ *testing.T, client *gitmock.MockBasedClient, projects string) {
				client.On("Clone", mock.Anything, "u", hiddenIn(projects), []git.CloneOption(nil)).Return(nil)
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
	gitOf(s).On("Clone", mock.Anything, "u", hiddenIn(projects), []git.CloneOption(nil)).Return(errGitFailed)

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
	tests := []struct {
		name       string
		fetchBlobs error
	}{
		{name: "fetches the index files together, then reads them"},
		{name: "a failed fetch of the index files still reads each", fetchBlobs: errGitFailed},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Arrange
			s := newTestService(t, t.TempDir(), nil)
			client := gitOf(s)
			var cloned string
			client.On("Clone", mock.Anything, "u", mock.Anything, browseCloneOptions()).Run(func(args mock.Arguments) { cloned = args.String(2) }).Return(nil)
			client.On("Fetch", mock.Anything, mock.Anything, "v1").Return(commitA, nil)
			client.On("ListFiles", mock.Anything, mock.Anything, commitA).Return([]string{
				"README.md", "a.feature",
				"features/index.yaml", "features/b.feature", "features/c.feature", "features/deep/x.txt", "features/deep/y.feature", ".hidden/z.feature",
				"features/values.json", "features/.hidden/h.feature", "features/deep/deeper/w.feature",
				"other/index.yaml", "other/index.json", "other/values.yaml", "other/values.json", "other/o.feature",
				"broken/index.yaml", "dotted./in/d.feature",
			}, nil)
			// The index files and, for a folder with an index, the feature files a run of it finds.
			client.On("FetchBlobs", mock.Anything, mock.Anything, commitA, []string{
				"broken/index.yaml", "features/b.feature", "features/c.feature", "features/deep/y.feature", "features/index.yaml", "other/o.feature",
			}).Return(tt.fetchBlobs)
			client.On("Show", mock.Anything, mock.Anything, commitA, "features/index.yaml").Return([]byte("name: F\ndescription: features\ntags: [smoke]\nparameters:\n  region: {}\n  pods: {}\ntypes:\n  replicas: {}\n"), nil)
			client.On("Show", mock.Anything, mock.Anything, commitA, "broken/index.yaml").Return([]byte("tags: [unclosed"), nil)
			client.On("Show", mock.Anything, mock.Anything, commitA, "features/b.feature").Return([]byte("Feature: B\n  Scenario: one\n    Given a\n  Scenario Outline: rows\n    Given <x>\n    Examples:\n      | x |\n      | 1 |\n      | 2 |\n"), nil)
			client.On("Show", mock.Anything, mock.Anything, commitA, "features/c.feature").Return([]byte("not a feature\n"), nil)
			client.On("Show", mock.Anything, mock.Anything, commitA, "features/deep/y.feature").Return([]byte("Feature: Y\n  Scenario: nested\n    Given a\n"), nil)
			client.On("Show", mock.Anything, mock.Anything, commitA, "other/o.feature").Return(nil, errGitFailed)

			// Act
			got, err := s.Browse(t.Context(), "u", "v1")

			// Assert
			require.NoError(t, err)
			assert.Equal(t, model.Tree{Commit: commitA, Folders: []model.Folder{
				{Path: "", NumberOfFeatures: 4},
				{Path: ".hidden", NumberOfFeatures: 1},
				{Path: "broken", Index: true, IndexFile: "index.yaml"},
				{Path: "dotted.", NumberOfFeatures: 1},
				{Path: "dotted./in", NumberOfFeatures: 1},
				{
					Path: "features", NumberOfFeatures: 3, Index: true, Name: "F", Description: "features", Tags: []string{"smoke"},
					IndexFile: "index.yaml", ValuesFile: "values.json", NumberOfScenarios: 4, NumberOfParameters: 2, NumberOfTypes: 1,
				},
				{Path: "features/.hidden", NumberOfFeatures: 1},
				{Path: "features/deep", NumberOfFeatures: 2},
				{Path: "features/deep/deeper", NumberOfFeatures: 1},
				{Path: "other", NumberOfFeatures: 1, Index: true, IndexFile: "index.yaml", ValuesFile: "values.yaml"},
			}}, got)
			assert.NoDirExists(t, cloned, "the temporary clone is removed")
			client.AssertExpectations(t)
		})
	}
}

func TestProjectServiceBrowseRemovesTheCloneWhenGitFails(t *testing.T) {
	// Arrange
	s := newTestService(t, t.TempDir(), nil)
	var cloned string
	gitOf(s).On("Clone", mock.Anything, "u", mock.Anything, browseCloneOptions()).Run(func(args mock.Arguments) { cloned = args.String(2) }).Return(errGitFailed)

	// Act
	_, err := s.Browse(t.Context(), "u", "main")

	// Assert
	assert.ErrorIs(t, err, git.ErrGit)
	assert.NotEmpty(t, cloned)
	assert.NoDirExists(t, cloned)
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

func TestProjectServiceReportsALocalProjectsFolderChangeAsAddedAt(t *testing.T) {
	// Arrange
	home, projects := newHome(t)
	writeFiles(t, projects, map[string]string{"local/index.yaml": "description: local\n"})
	changed := time.Date(2026, 11, 30, 8, 0, 0, 0, time.FixedZone("", 3600))
	require.NoError(t, os.Chtimes(filepath.Join(projects, "local"), changed, changed))
	s := newTestService(t, home, nil)

	// Act
	got, getErr := s.Get(t.Context(), "local")
	listed, listErr := s.List(t.Context())

	// Assert
	require.NoError(t, getErr)
	require.NoError(t, listErr)
	assert.Equal(t, changed.UTC(), got.AddedAt)
	require.Len(t, listed, 1)
	assert.Equal(t, changed.UTC(), listed[0].AddedAt)
}

func TestProjectServiceGetReportsAddedAt(t *testing.T) {
	// Arrange
	home, projects := newHome(t)
	writeFiles(t, projects, map[string]string{"ci/.git/sauron.json": `{"uri":"u","ref":"main","addedAt":"2026-12-02T10:00:00Z"}`})
	s := newTestService(t, home, nil)
	gitOf(s).On("Changed", mock.Anything, filepath.Join(projects, "ci")).Return(nil, nil)

	// Act
	got, err := s.Get(t.Context(), "ci")

	// Assert
	require.NoError(t, err)
	assert.Equal(t, time.Date(2026, 12, 2, 10, 0, 0, 0, time.UTC), got.AddedAt)
}

func TestProjectServiceReadFile(t *testing.T) {
	tests := []struct {
		name    string
		project string
		file    string
		want    string
		wantErr error
	}{
		{name: "a feature file", project: "alpha", file: "a.feature", want: "Feature: A\n"},
		{name: "the index", project: "alpha", file: "index.yaml", want: "name: Alpha\ndescription: the alpha project\ntags: [smoke, api]\n"},
		{name: "1 MiB", project: "big", file: "limit.feature", want: strings.Repeat("a", 1<<20)},
		{name: "over 1 MiB", project: "big", file: "large.feature", wantErr: ErrFileTooLarge},
		{name: "missing", project: "alpha", file: "missing.feature", wantErr: os.ErrNotExist},
		{name: "a directory", project: "big", file: "folder.feature", wantErr: os.ErrNotExist},
		{name: "a file a run does not read", project: "big", file: "notes.txt", wantErr: os.ErrNotExist},
		{name: "a feature file one folder down", project: "alpha", file: "nested/d.feature", want: "Feature: D\n"},
		{name: "a feature file two folders down", project: "big", file: "sub/deep/z.feature", wantErr: os.ErrNotExist},
		{name: "a feature file through a linked folder", project: "big", file: "linked/z.feature", wantErr: os.ErrNotExist},
		{name: "a parent", project: "alpha", file: "../beta/e.feature", wantErr: os.ErrNotExist},
		{name: "an absolute path", project: "alpha", file: "/etc/passwd", wantErr: os.ErrNotExist},
		{name: "a link out of the project", project: "big", file: "escape.feature", wantErr: ErrFileUnreadable},
		{name: "an unknown project", project: "missing", file: "a.feature", wantErr: execservice.ErrProjectNotFound},
		{name: "a folder with no index", project: "nofile", file: "a.feature", wantErr: execservice.ErrProjectNotFound},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Arrange
			home := arrangeProjects(t)
			projects := filepath.Join(home, "projects")
			writeFiles(t, projects, map[string]string{
				"big/index.yaml":         "description: big\n",
				"big/limit.feature":      strings.Repeat("a", 1<<20),
				"big/large.feature":      strings.Repeat("a", 1<<20+1),
				"big/notes.txt":          "not a project file\n",
				"big/sub/z.feature":      "Feature: Z\n",
				"big/sub/deep/z.feature": "Feature: Z\n",
				"alpha/../x/y.txt":       "unused",
			})
			require.NoError(t, os.Mkdir(filepath.Join(projects, "big", "folder.feature"), 0o750))
			secret := filepath.Join(t.TempDir(), "x.feature")
			require.NoError(t, os.WriteFile(secret, []byte("Feature: out\n"), 0o600))
			require.NoError(t, os.Symlink(secret, filepath.Join(projects, "big", "escape.feature")))
			require.NoError(t, os.Symlink("sub", filepath.Join(projects, "big", "linked")))
			s := newTestService(t, home, nil)

			// Act
			got, err := s.ReadFile(t.Context(), tt.project, "", tt.file)

			// Assert
			if tt.wantErr != nil {
				assert.ErrorIs(t, err, tt.wantErr)
				assert.Nil(t, got)
				return
			}
			require.NoError(t, err)
			assert.Equal(t, tt.want, string(got))
		})
	}
}
