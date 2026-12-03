package service

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"strings"

	"go.uber.org/zap"

	"github.com/raitonbl/sauron/cli/internal/app/config"
	"github.com/raitonbl/sauron/cli/internal/execution/model"
	"github.com/raitonbl/sauron/cli/internal/execution/service"
	"github.com/raitonbl/sauron/cli/internal/project/service/git"
)

// The command line's: cmd calls them before its graph exists, so that the project's values reach the configuration
// before the scenarios read them.

// A folder (a local project; its index is optional on the command line), or a .feature file: its folder as a
// project with Name "" and no index read.
func OpenLocal(path string, cfg config.Configuration) (*service.ProjectSource, error) {
	// Stat, not open: opening a FIFO given as the feature file would consume the run's own read of it.
	info, err := os.Stat(path)
	if err != nil {
		return nil, fmt.Errorf("project: %w", err)
	}
	p := model.Project{Kind: model.ProjectKindLocal, Path: path}
	dir := path
	if !info.IsDir() {
		dir = filepath.Dir(path)
		p.Path = dir
	} else if abs, err := filepath.Abs(path); err == nil {
		p.Name = filepath.Base(abs)
	}
	root, err := os.OpenRoot(dir)
	if err != nil {
		return nil, fmt.Errorf("project: %w", err)
	}
	if info.IsDir() {
		configDecoder.describe(root, cfg.Types, &p)
	}
	return service.NewProjectSource(p, root, nil), nil
}

// The Git project of home with exactly this URI and sub-path when one is added: fetch ref (the project's own when
// ref is ""), with no reset, and a worktree at that commit in a temporary folder; release removes the worktree and
// the folder. Otherwise a clone into a temporary folder at ref ("main" when ""), removed by release.
func OpenGit(ctx context.Context, cfg config.Configuration, uri, ref, subPath string) (*service.ProjectSource, error) {
	return newProjectService(cfg, nil, git.New(), zap.NewNop()).openGit(ctx, uri, ref, subPath)
}

func (s *projectService) openGit(ctx context.Context, uri, ref, subPath string) (*service.ProjectSource, error) {
	if e, ok := s.added(uri, subPath); ok {
		return s.openAdded(ctx, e, ref)
	}
	if ref == "" {
		ref = DefaultRef
	}
	dir, err := os.MkdirTemp("", "sauron-git-")
	if err != nil {
		return nil, fmt.Errorf("project: %w", err)
	}
	release := func() error { return os.RemoveAll(dir) }
	commit, err := s.cloneAt(ctx, uri, ref, dir)
	if err != nil {
		return nil, errors.Join(err, release())
	}
	p := model.Project{Name: nameOf(uri, subPath), Kind: model.ProjectKindGit, Path: dir, URI: uri, Ref: ref, SubPath: subPath, Commit: commit}
	return s.sourceAt(entry{Project: p}, dir, release)
}

// Fetched with no reset, so that the server's view of the clone does not move under it.
func (s *projectService) openAdded(ctx context.Context, e entry, ref string) (*service.ProjectSource, error) {
	if ref == "" {
		ref = e.Ref
	}
	dir, err := os.MkdirTemp("", "sauron-run-")
	if err != nil {
		return nil, fmt.Errorf("project: %w", err)
	}
	clone, worktree := e.Path, filepath.Join(dir, "worktree")
	var commit string
	err = s.underLock(ctx, clone, func() (err error) {
		if commit, err = s.git.Fetch(ctx, clone, ref); err != nil {
			return err
		}
		return s.git.AddWorktree(ctx, clone, worktree, commit)
	})
	if err != nil {
		return nil, errors.Join(err, os.RemoveAll(dir))
	}
	release := func() error {
		// Released as the command ends, also when it was interrupted.
		ctx := context.WithoutCancel(ctx)
		err := s.underLock(ctx, clone, func() error { return s.git.RemoveWorktree(ctx, clone, worktree) })
		return errors.Join(err, os.RemoveAll(dir))
	}
	e.Path, e.Ref, e.Commit = worktree, ref, commit
	return s.sourceAt(e, worktree, release)
}

// The added Git project of exactly this URI and sub-path; a folder that cannot be read is skipped.
func (s *projectService) added(uri, subPath string) (entry, bool) {
	projects, err := s.openProjects()
	if err != nil {
		return entry{}, false
	}
	defer func() { _ = projects.Close() }()
	folders, _ := fs.ReadDir(projects.FS(), ".")
	for _, folder := range folders {
		e, err := s.listedEntry(projects, folder.Name())
		if err == nil && e.Kind == model.ProjectKindGit && e.URI == uri && e.SubPath == subPath {
			return e, true
		}
	}
	return entry{}, false
}

// The working tree of dir is the commit ref names.
func (s *projectService) cloneAt(ctx context.Context, uri, ref, dir string) (string, error) {
	if err := s.git.Clone(ctx, uri, dir); err != nil {
		return "", err
	}
	return s.resetTo(ctx, dir, ref, "")
}

// The sub-path's last element, else the URI's without .git.
func nameOf(uri, subPath string) string {
	if subPath != "" {
		return path.Base(subPath)
	}
	name := strings.TrimRight(uri, "/")
	name = name[strings.LastIndexAny(name, "/:")+1:]
	return strings.TrimSuffix(name, ".git")
}
