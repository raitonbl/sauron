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

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"

	"github.com/raitonbl/sauron/cli/internal/app/config"
	execmodel "github.com/raitonbl/sauron/cli/internal/execution/model"
	execservice "github.com/raitonbl/sauron/cli/internal/execution/service"
	execmock "github.com/raitonbl/sauron/cli/internal/execution/service/mock"
)

const gitMarker = `{"uri":"https://example.com/r.git","ref":"main","subPath":"features","description":"from the marker","tags":["marker"]}`

func arrangeProjects(t *testing.T) (home string) {
	t.Helper()
	home, projects := newHome(t)
	writeFiles(t, projects, map[string]string{
		// local: YAML index, three feature files directly in it (a hidden one counts), one in a subfolder (does not)
		"alpha/index.yaml":                   "name: Alpha\ndescription: the alpha project\ntags: [smoke, api]\n",
		"alpha/a.feature":                    "Feature: A\n",
		"alpha/b.feature":                    "Feature: B\n",
		"alpha/.c.feature":                   "Feature: C\n",
		"alpha/nested/d.feature":             "Feature: D\n",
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
	features := map[string]int{"alpha": 3, "beta": 1, "delta": 1, "gamma": 1, "plain": 0}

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
	tests := []struct {
		name    string
		project string
		want    string
		wantErr error
	}{
		{name: "a local project", project: "alpha", want: "the alpha project"},
		{name: "a Git project, its marker wins", project: "gamma", want: "from the marker"},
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
			s := newTestService(t, arrangeProjects(t), nil)

			// Act
			got, err := s.Get(t.Context(), tt.project)

			// Assert
			if tt.wantErr != nil {
				assert.ErrorIs(t, err, tt.wantErr)
				return
			}
			require.NoError(t, err)
			assert.Equal(t, tt.project, got.Name)
			assert.Equal(t, tt.want, got.Description)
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
