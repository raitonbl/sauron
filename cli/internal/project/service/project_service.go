package service

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"slices"
	"strings"
	"syscall"
	"time"

	"go.uber.org/zap"

	"github.com/raitonbl/sauron/cli/internal/app/config"
	execmodel "github.com/raitonbl/sauron/cli/internal/execution/model"
	execservice "github.com/raitonbl/sauron/cli/internal/execution/service"
	"github.com/raitonbl/sauron/cli/internal/project/model"
	"github.com/raitonbl/sauron/cli/internal/project/service/git"
)

// Both the ProjectService and execution's ProjectResolver.
type projectService struct {
	cfg        config.Configuration
	executions execservice.ExecutionService
	git        git.Client
	logger     *zap.Logger
	decode     decoder
	// The clone's lock; a field so that a test need not lock a real clone.
	lock func(ctx context.Context, dir string) (unlock func() error, err error)
	now  func() time.Time
}

func newProjectService(cfg config.Configuration, executions execservice.ExecutionService, client git.Client, logger *zap.Logger) *projectService {
	return &projectService{cfg: cfg, executions: executions, git: client, logger: logger, decode: configDecoder, lock: git.Lock, now: time.Now}
}

func (s *projectService) List(ctx context.Context) ([]model.Summary, error) {
	projects, err := s.openProjects()
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	defer func() { _ = projects.Close() }()
	entries, err := fs.ReadDir(projects.FS(), ".")
	if err != nil {
		return nil, fmt.Errorf("project: list %s: %w", projects.Name(), err)
	}
	var all []model.Summary
	for _, entry := range entries {
		if err := ctx.Err(); err != nil {
			return nil, fmt.Errorf("project: list: %w", err)
		}
		if isHidden(entry.Name()) {
			continue
		}
		summary, err := s.summary(projects, entry.Name())
		switch {
		case errors.Is(err, execservice.ErrProjectNotFound):
		case err != nil:
			// One unreadable folder does not hide the others.
			s.logger.Warn("a project could not be read", zap.String("project", entry.Name()), zap.Error(err))
		default:
			all = append(all, summary)
		}
	}
	return all, nil
}

func (s *projectService) Get(_ context.Context, name string) (model.Summary, error) {
	projects, err := s.openProjects()
	if errors.Is(err, fs.ErrNotExist) {
		return model.Summary{}, execservice.ErrProjectNotFound
	}
	if err != nil {
		return model.Summary{}, err
	}
	defer func() { _ = projects.Close() }()
	return s.summary(projects, name)
}

// The name is reserved by making its empty folder; the clone lands in a hidden sibling, gets its marker and replaces
// the reserved folder. A failed or cancelled add removes both.
func (s *projectService) Add(ctx context.Context, req AddRequest) (model.Summary, error) {
	if !isDirectName(req.Name) || isHidden(req.Name) {
		return model.Summary{}, fmt.Errorf("project: %q is not a folder name", req.Name)
	}
	if err := os.MkdirAll(s.projectsDir(), 0o750); err != nil {
		return model.Summary{}, fmt.Errorf("project: %w", err)
	}
	reserved := filepath.Join(s.projectsDir(), req.Name)
	if err := os.Mkdir(reserved, 0o750); errors.Is(err, fs.ErrExist) {
		return model.Summary{}, ErrNameTaken
	} else if err != nil {
		return model.Summary{}, fmt.Errorf("project: %w", err)
	}
	clone, err := os.MkdirTemp(s.projectsDir(), "."+req.Name+"-")
	if err != nil {
		return model.Summary{}, errors.Join(fmt.Errorf("project: %w", err), os.Remove(reserved))
	}
	if err := s.addClone(ctx, req, clone, reserved); err != nil {
		// Remove, not RemoveAll: whatever someone else put in the reserved folder is theirs.
		return model.Summary{}, errors.Join(err, os.RemoveAll(clone), os.Remove(reserved))
	}
	return s.Get(ctx, req.Name)
}

func (s *projectService) addClone(ctx context.Context, req AddRequest, clone, reserved string) error {
	if err := s.git.Clone(ctx, req.URI, clone); err != nil {
		return err
	}
	commit, err := s.git.Fetch(ctx, clone, req.Ref)
	if err != nil {
		return err
	}
	if err := s.checkSubPath(ctx, clone, commit, req.SubPath); err != nil {
		return err
	}
	if err := s.git.Reset(ctx, clone, commit); err != nil {
		return err
	}
	return s.underLock(ctx, clone, func() error {
		marker := git.Marker{URI: req.URI, Ref: req.Ref, SubPath: req.SubPath, Description: req.Description, Tags: req.Tags, AddedAt: s.now().UTC()}
		if err := git.WriteMarker(clone, marker); err != nil {
			return err
		}
		// syscall's, not os.Rename, which refuses an existing folder: rename(2) replaces an empty one atomically.
		if err := syscall.Rename(clone, reserved); err != nil {
			return fmt.Errorf("project: %s: %w", req.Name, err)
		}
		return nil
	})
}

func (s *projectService) UpdateRef(ctx context.Context, name, ref string) (model.Summary, error) {
	p, _, err := s.lookup(name)
	if err != nil {
		return model.Summary{}, err
	}
	if p.Kind != execmodel.ProjectKindGit {
		return model.Summary{}, ErrNotGit
	}
	err = s.underLock(ctx, p.Path, func() error {
		marker, err := git.ReadMarker(p.Path)
		if err != nil {
			return err
		}
		commit, err := s.git.Fetch(ctx, p.Path, ref)
		if err != nil {
			return err
		}
		if err := s.checkSubPath(ctx, p.Path, commit, marker.SubPath); err != nil {
			return err
		}
		if err := s.git.Reset(ctx, p.Path, commit); err != nil {
			return err
		}
		marker.Ref = ref
		return git.WriteMarker(p.Path, marker)
	})
	if err != nil {
		return model.Summary{}, err
	}
	return s.Get(ctx, name)
}

func (s *projectService) Fetch(ctx context.Context, name string) (string, error) {
	p, _, err := s.lookup(name)
	if err != nil || p.Kind != execmodel.ProjectKindGit {
		return "", err
	}
	var commit string
	err = s.underLock(ctx, p.Path, func() error {
		marker, err := git.ReadMarker(p.Path)
		if err != nil {
			return err
		}
		fetched, err := s.git.Fetch(ctx, p.Path, marker.Ref)
		if err != nil {
			return err
		}
		if err := s.git.Reset(ctx, p.Path, fetched); err != nil {
			return err
		}
		commit = fetched
		return nil
	})
	if err != nil {
		return "", err
	}
	return commit, nil
}

// The folder is deleted through the projects root, which removes a link and never follows it.
func (s *projectService) Remove(ctx context.Context, name string) (err error) {
	projects, err := s.openProjects()
	if errors.Is(err, fs.ErrNotExist) {
		return execservice.ErrProjectNotFound
	}
	if err != nil {
		return err
	}
	defer func() { _ = projects.Close() }()
	dir, _, isGit, err := identify(projects, name)
	if err != nil {
		return err
	}
	_ = dir.Close()
	return s.executions.RemoveProject(name, func() error {
		// A request that waited on the project's lock finds it removed by the one before.
		if _, err := projects.Lstat(name); errors.Is(err, fs.ErrNotExist) {
			return execservice.ErrProjectNotFound
		}
		remove := func() error {
			if err := projects.RemoveAll(name); err != nil {
				return fmt.Errorf("project: remove %s: %w", name, err)
			}
			return nil
		}
		if isGit {
			return s.underLock(ctx, filepath.Join(s.projectsDir(), name), remove)
		}
		return remove()
	})
}

func (s *projectService) ReadFile(ctx context.Context, name, commit, file string) ([]byte, error) {
	if !isDirectName(file) {
		return nil, fmt.Errorf("project: %q is not a name directly in the project: %w", file, fs.ErrNotExist)
	}
	src, err := s.Open(ctx, name, commit)
	if err != nil {
		return nil, err
	}
	defer func() { _ = src.Close() }()
	return readFile(src.Root, file)
}

func (s *projectService) Browse(ctx context.Context, uri, ref string) (model.Tree, error) {
	dir, err := os.MkdirTemp("", "sauron-browse-")
	if err != nil {
		return model.Tree{}, fmt.Errorf("project: %w", err)
	}
	defer func() { _ = os.RemoveAll(dir) }()
	if err := s.git.Clone(ctx, uri, dir); err != nil {
		return model.Tree{}, err
	}
	commit, err := s.git.Fetch(ctx, dir, ref)
	if err != nil {
		return model.Tree{}, err
	}
	files, err := s.git.ListFiles(ctx, dir, commit)
	if err != nil {
		return model.Tree{}, err
	}
	return model.Tree{Commit: commit, Folders: s.folders(ctx, dir, commit, files)}, nil
}

// Every folder of files, sorted, with its feature files and its index's prefill.
func (s *projectService) folders(ctx context.Context, dir, commit string, files []string) []model.Folder {
	byPath := map[string]*model.Folder{"": {}}
	indexes := map[string][]string{}
	for _, file := range files {
		for p := path.Dir(file); p != "."; p = path.Dir(p) {
			if _, ok := byPath[p]; ok {
				break
			}
			byPath[p] = &model.Folder{Path: p}
		}
		folder := path.Dir(file)
		if folder == "." {
			folder = ""
		}
		switch name := path.Base(file); {
		case path.Ext(name) == featureExtension:
			byPath[folder].NumberOfFeatures++
		case slices.Contains(indexFiles, name):
			indexes[folder] = append(indexes[folder], name)
		}
	}
	all := make([]model.Folder, 0, len(byPath))
	for p, f := range byPath {
		f.Index = len(indexes[p]) > 0
		// Two index files leave the prefill empty: neither is the project's.
		if len(indexes[p]) == 1 {
			s.prefill(ctx, dir, commit, path.Join(p, indexes[p][0]), f)
		}
		all = append(all, *f)
	}
	slices.SortFunc(all, func(a, b model.Folder) int { return strings.Compare(a.Path, b.Path) })
	return all
}

// Left empty when the index cannot be read.
// shortcut: git's blob is read whole before its size is checked; ask git for the size first if huge index files appear.
func (s *projectService) prefill(ctx context.Context, dir, commit, file string, f *model.Folder) {
	data, err := s.git.Show(ctx, dir, commit, file)
	if err != nil || len(data) > maxFileBytes {
		return
	}
	index, err := s.decode.index(path.Base(file), data, s.cfg.Types)
	if err != nil {
		return
	}
	f.Name, f.Description, f.Tags = index.Name, index.Description, index.Tags
}

// A Git project's clone is read at its HEAD under the clone's lock, which Open releases before it returns (a Create
// holds the source while Checkout takes the lock). A local project's folder is read in place.
func (s *projectService) Open(ctx context.Context, name, commit string) (*execservice.ProjectSource, error) {
	p, _, err := s.lookup(name)
	if err != nil {
		return nil, err
	}
	if p.Kind != execmodel.ProjectKindGit {
		return s.source(name)
	}
	var src *execservice.ProjectSource
	err = s.underLock(ctx, p.Path, func() error {
		opened, err := s.source(name)
		if err != nil {
			return err
		}
		head, err := s.git.Head(ctx, p.Path)
		if err == nil && commit != "" && commit != head {
			err = fmt.Errorf("%w: %s is at %s", execservice.ErrCommitChanged, name, head)
		}
		if err != nil {
			_ = opened.Close()
			return err
		}
		opened.Commit = head
		src = opened
		return nil
	})
	if err != nil {
		if src != nil {
			_ = src.Close()
		}
		return nil, err
	}
	return src, nil
}

// A Git project gets a worktree at commit (HEAD when "") in <dir>/worktree, made under the clone's lock; the source
// reads it and has no release, since the worktree goes with dir. A local project's folder is read in place.
func (s *projectService) Checkout(ctx context.Context, name, commit, dir string) (*execservice.ProjectSource, error) {
	p, marker, err := s.lookup(name)
	if err != nil {
		return nil, err
	}
	if p.Kind != execmodel.ProjectKindGit {
		return s.source(name)
	}
	worktree := filepath.Join(dir, "worktree")
	err = s.underLock(ctx, p.Path, func() (err error) {
		if commit == "" {
			if commit, err = s.git.Head(ctx, p.Path); err != nil {
				return err
			}
		}
		return s.git.AddWorktree(ctx, p.Path, worktree, commit)
	})
	if err != nil {
		return nil, err
	}
	p.Commit = commit
	return s.sourceAt(p, marker, worktree, nil)
}

func (s *projectService) source(name string) (*execservice.ProjectSource, error) {
	p, _, content, err := s.read(name)
	if err != nil {
		return nil, err
	}
	return execservice.NewProjectSource(p, content, nil), nil
}

// The project read from dir, a clone or a worktree of it; release runs when it cannot be read, else on Close.
func (s *projectService) sourceAt(p execmodel.Project, marker git.Marker, dir string, release func() error) (*execservice.ProjectSource, error) {
	base, err := os.OpenRoot(dir)
	if err == nil {
		defer func() { _ = base.Close() }()
		var content *os.Root
		if p, content, err = s.describeAt(p, marker, base); err == nil {
			return execservice.NewProjectSource(p, content, release), nil
		}
	}
	if release != nil {
		err = errors.Join(err, release())
	}
	return nil, fmt.Errorf("project: %w", err)
}

// Runs f holding dir's clone lock.
func (s *projectService) underLock(ctx context.Context, dir string, f func() error) (err error) {
	unlock, err := s.lock(ctx, dir)
	if errors.Is(err, fs.ErrNotExist) {
		return execservice.ErrProjectNotFound
	}
	if err != nil {
		return fmt.Errorf("project: lock %s: %w", filepath.Base(dir), err)
	}
	defer func() { err = errors.Join(err, unlock()) }()
	// The lock may be the unlinked file of a clone that Remove deleted while this waited.
	if _, err := os.Stat(dir); errors.Is(err, fs.ErrNotExist) {
		return execservice.ErrProjectNotFound
	}
	return f()
}

// ErrSubPathNotFound unless sub is "" or a folder at commit.
func (s *projectService) checkSubPath(ctx context.Context, dir, commit, sub string) error {
	if sub == "" {
		return nil
	}
	files, err := s.git.ListFiles(ctx, dir, commit)
	if err != nil {
		return err
	}
	if !slices.ContainsFunc(files, func(f string) bool { return strings.HasPrefix(f, sub+"/") }) {
		return fmt.Errorf("%w: %s", ErrSubPathNotFound, sub)
	}
	return nil
}

func (s *projectService) projectsDir() string {
	return filepath.Join(s.cfg.Home, "projects")
}

// The caller closes it. fs.ErrNotExist when home has no projects folder.
func (s *projectService) openProjects() (*os.Root, error) {
	root, err := os.OpenRoot(s.projectsDir())
	if err != nil {
		return nil, fmt.Errorf("project: open %s: %w", s.projectsDir(), err)
	}
	return root, nil
}

// The project name of the home as its folder and marker say, nothing read from its index.
func (s *projectService) lookup(name string) (execmodel.Project, git.Marker, error) {
	projects, err := s.openProjects()
	if errors.Is(err, fs.ErrNotExist) {
		return execmodel.Project{}, git.Marker{}, execservice.ErrProjectNotFound
	}
	if err != nil {
		return execmodel.Project{}, git.Marker{}, err
	}
	defer func() { _ = projects.Close() }()
	dir, marker, isGit, err := identify(projects, name)
	if err != nil {
		return execmodel.Project{}, git.Marker{}, err
	}
	_ = dir.Close()
	return s.projectOf(name, marker, isGit), marker, nil
}

func (s *projectService) projectOf(name string, marker git.Marker, isGit bool) execmodel.Project {
	p := execmodel.Project{Name: name, Kind: execmodel.ProjectKindLocal, Path: filepath.Join(s.projectsDir(), name)}
	if isGit {
		p.Kind, p.URI, p.Ref, p.SubPath = execmodel.ProjectKindGit, marker.URI, marker.Ref, marker.SubPath
	}
	return p
}

// Opens the project name of the home to read; the caller closes the root, which is the project's folder, or a Git
// project's sub-path.
func (s *projectService) read(name string) (execmodel.Project, git.Marker, *os.Root, error) {
	projects, err := s.openProjects()
	if errors.Is(err, fs.ErrNotExist) {
		return execmodel.Project{}, git.Marker{}, nil, execservice.ErrProjectNotFound
	}
	if err != nil {
		return execmodel.Project{}, git.Marker{}, nil, err
	}
	defer func() { _ = projects.Close() }()
	return s.readIn(projects, name)
}

func (s *projectService) readIn(projects *os.Root, name string) (execmodel.Project, git.Marker, *os.Root, error) {
	dir, marker, isGit, err := identify(projects, name)
	if err != nil {
		return execmodel.Project{}, marker, nil, err
	}
	defer func() { _ = dir.Close() }()
	p, content, err := s.describeAt(s.projectOf(name, marker, isGit), marker, dir)
	return p, marker, content, err
}

// p read through base, the project's folder, a clone or a worktree of it: its sub-path, index and values, with the
// marker's description and tags over the index's. The caller closes content.
func (s *projectService) describeAt(p execmodel.Project, marker git.Marker, base *os.Root) (execmodel.Project, *os.Root, error) {
	sub := "."
	if marker.SubPath != "" {
		sub = filepath.FromSlash(marker.SubPath)
	}
	content, err := base.OpenRoot(sub)
	if err != nil {
		return execmodel.Project{}, nil, fmt.Errorf("project: open %s: %w", p.Name, err)
	}
	s.decode.describe(content, s.cfg.Types, &p)
	if marker.Description != "" {
		p.Description = marker.Description
	}
	if len(marker.Tags) > 0 {
		p.Tags = marker.Tags
	}
	return p, content, nil
}

func (s *projectService) summary(projects *os.Root, name string) (model.Summary, error) {
	p, marker, content, err := s.readIn(projects, name)
	if err != nil {
		return model.Summary{}, err
	}
	defer func() { _ = content.Close() }()
	n, err := countFeatures(content)
	if err != nil {
		return model.Summary{}, err
	}
	return model.Summary{Project: p, NumberOfFeatures: n, AddedAt: marker.AddedAt}, nil
}

// The project's folder, opened through the projects root, and its marker when Sauron cloned it. A name that is not a
// project is execservice.ErrProjectNotFound: a path, a hidden folder, a file, a link out, a folder with neither a
// marker nor an index. The caller closes dir.
func identify(projects *os.Root, name string) (dir *os.Root, marker git.Marker, isGit bool, err error) {
	if !isDirectName(name) || isHidden(name) {
		return nil, marker, false, execservice.ErrProjectNotFound
	}
	// The exact entry: a case-insensitive filesystem opens "ALPHA" as alpha, which the scheduler and the store key apart.
	if entries, _ := fs.ReadDir(projects.FS(), "."); !slices.ContainsFunc(entries, func(e fs.DirEntry) bool { return e.Name() == name }) {
		return nil, marker, false, execservice.ErrProjectNotFound
	}
	if dir, err = projects.OpenRoot(name); err != nil {
		return nil, marker, false, fmt.Errorf("%w: %w", execservice.ErrProjectNotFound, err)
	}
	if marker, isGit, err = readMarker(dir); err != nil {
		_ = dir.Close()
		return nil, marker, false, err
	}
	if !isGit {
		if file, _ := findOne(dir, indexFiles); file == "" {
			_ = dir.Close()
			return nil, marker, false, execservice.ErrProjectNotFound
		}
	}
	return dir, marker, isGit, nil
}
