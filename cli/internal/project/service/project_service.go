package service

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io/fs"
	"maps"
	"os"
	"path"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"sync"
	"syscall"
	"time"

	gherkin "github.com/cucumber/gherkin/go/v42"
	"go.uber.org/zap"

	"github.com/raitonbl/sauron/cli/internal/app/config"
	execmodel "github.com/raitonbl/sauron/cli/internal/execution/model"
	execservice "github.com/raitonbl/sauron/cli/internal/execution/service"
	"github.com/raitonbl/sauron/cli/internal/project/model"
	"github.com/raitonbl/sauron/cli/internal/project/service/git"
	pkgfs "github.com/raitonbl/sauron/cli/pkg/fs"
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
	// Serializes SaveValues: a local project has no clone lock, and one server per home is assumed.
	values sync.Mutex
}

func newProjectService(cfg config.Configuration, executions execservice.ExecutionService, client git.Client, logger *zap.Logger) *projectService {
	return &projectService{cfg: cfg, executions: executions, git: client, logger: logger, decode: configDecoder, lock: git.Lock, now: time.Now}
}

func (s *projectService) List(ctx context.Context) ([]model.Summary, error) {
	projects, err := s.openProjects()
	if errors.Is(err, execservice.ErrProjectNotFound) {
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
		e, err := s.listedEntry(projects, entry.Name())
		var summary model.Summary
		if err == nil {
			summary, err = s.summary(projects, e)
		}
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

func (s *projectService) Get(ctx context.Context, name string) (model.Summary, error) {
	summary, err := s.get(name)
	if err == nil && summary.Kind == execmodel.ProjectKindGit {
		summary.PresetsChanged = s.presetsChanged(ctx, summary.Project)
	}
	return summary, err
}

func (s *projectService) get(name string) (model.Summary, error) {
	projects, err := s.openProjects()
	if err != nil {
		return model.Summary{}, err
	}
	defer func() { _ = projects.Close() }()
	e, err := s.entry(projects, name)
	if err != nil {
		return model.Summary{}, err
	}
	return s.summary(projects, e)
}

// A clone git cannot read is reported as unchanged: the project is still shown, and a fetch says what is wrong.
func (s *projectService) presetsChanged(ctx context.Context, p execmodel.Project) bool {
	changed, err := s.git.Changed(ctx, p.Path)
	if err != nil {
		s.logger.Warn("the clone's preset files could not be compared", zap.String("project", p.Name), zap.Error(err))
		return false
	}
	dir := path.Clean(p.SubPath)
	return slices.ContainsFunc(changed, func(p string) bool {
		_, preset := presetName(path.Base(p))
		return preset && path.Dir(p) == dir
	})
}

// The name is reserved by making its empty folder; the clone lands in a hidden sibling, gets its marker and replaces
// the reserved folder. A failed or cancelled add removes both.
func (s *projectService) Add(ctx context.Context, req AddRequest) (model.Summary, error) {
	if !pkgfs.IsName(req.Name) || isHidden(req.Name) {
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
	return s.get(req.Name)
}

func (s *projectService) addClone(ctx context.Context, req AddRequest, clone, reserved string) error {
	if err := s.git.Clone(ctx, req.URI, clone); err != nil {
		return err
	}
	if _, err := s.resetTo(ctx, clone, req.Ref, req.SubPath); err != nil {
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
	e, err := s.lookup(name)
	if err != nil {
		return model.Summary{}, err
	}
	if e.Kind != execmodel.ProjectKindGit {
		return model.Summary{}, ErrNotGit
	}
	err = s.underLock(ctx, e.Path, func() error {
		marker, err := git.ReadMarker(e.Path)
		if err != nil {
			return err
		}
		if _, err := s.resetTo(ctx, e.Path, ref, marker.SubPath); err != nil {
			return err
		}
		marker.Ref = ref
		return git.WriteMarker(e.Path, marker)
	})
	if err != nil {
		return model.Summary{}, err
	}
	return s.get(name)
}

func (s *projectService) Fetch(ctx context.Context, name string) (string, error) {
	e, err := s.lookup(name)
	if err != nil || e.Kind != execmodel.ProjectKindGit {
		return "", err
	}
	var commit string
	err = s.underLock(ctx, e.Path, func() error {
		marker, err := git.ReadMarker(e.Path)
		if err != nil {
			return err
		}
		commit, err = s.resetTo(ctx, e.Path, marker.Ref, marker.SubPath)
		return err
	})
	if err != nil {
		return "", err
	}
	return commit, nil
}

// The folder is deleted through the projects root, which removes a link and never follows it.
func (s *projectService) Remove(ctx context.Context, name string) (err error) {
	projects, err := s.openProjects()
	if err != nil {
		return err
	}
	defer func() { _ = projects.Close() }()
	e, err := s.entry(projects, name)
	if err != nil {
		return err
	}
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
		if e.Kind == execmodel.ProjectKindGit {
			return s.underLock(ctx, filepath.Join(s.projectsDir(), name), remove)
		}
		return remove()
	})
}

func (s *projectService) ReadFile(ctx context.Context, name, commit, file string) ([]byte, error) {
	if !IsProjectFile(file) {
		return nil, fmt.Errorf("project: %q is not a file a run reads directly in the project: %w", file, fs.ErrNotExist)
	}
	src, err := s.Open(ctx, name, commit)
	if err != nil {
		return nil, err
	}
	defer func() { _ = src.Close() }()
	// A run never reads a feature file through a linked folder, so neither does this.
	if dir := path.Dir(file); dir != "." {
		if info, err := src.Root.Lstat(dir); err != nil || !info.IsDir() {
			return nil, fmt.Errorf("project: %s: %w", file, fs.ErrNotExist)
		}
	}
	return readFile(src.Root, filepath.FromSlash(file))
}

func (s *projectService) Browse(ctx context.Context, uri, ref string) (model.Tree, error) {
	dir, err := os.MkdirTemp("", "sauron-browse-")
	if err != nil {
		return model.Tree{}, fmt.Errorf("project: %w", err)
	}
	defer func() { _ = os.RemoveAll(dir) }()
	if err := s.git.Clone(ctx, uri, dir, git.WithoutBlobs(), git.WithoutMaintenance()); err != nil {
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

// Every folder of files, sorted, with its feature files, its index's prefill and, when it holds an index, its counts.
func (s *projectService) folders(ctx context.Context, dir, commit string, files []string) []model.Folder {
	byPath, indexes, features := s.foldersOf(files)
	prefilled := map[string]*model.Folder{}
	var blobs []string
	for p, f := range byPath {
		f.NumberOfFeatures = len(features[p])
		if !f.Index {
			continue
		}
		blobs = append(blobs, features[p]...)
		// Two index files leave the prefill empty: neither is the project's.
		if len(indexes[p]) == 1 {
			prefilled[path.Join(p, f.IndexFile)] = f
		}
	}
	blobs = slices.AppendSeq(blobs, maps.Keys(prefilled))
	slices.Sort(blobs)
	// Not fatal: Show fetches a missing blob itself, one round trip each.
	_ = s.git.FetchBlobs(ctx, dir, commit, slices.Compact(blobs))
	for file, f := range prefilled {
		s.prefill(ctx, dir, commit, file, f)
	}
	// A feature file of a folder with an index and of its parent's is read once.
	scenarios := map[string]int{}
	all := make([]model.Folder, 0, len(byPath))
	for p, f := range byPath {
		for _, file := range features[p] {
			if !f.Index {
				break
			}
			if _, ok := scenarios[file]; !ok {
				scenarios[file] = s.countScenarios(ctx, dir, commit, file)
			}
			f.NumberOfScenarios += scenarios[file]
		}
		all = append(all, *f)
	}
	slices.SortFunc(all, func(a, b model.Folder) int { return strings.Compare(a.Path, b.Path) })
	return all
}

// Each folder of files with its index and values file set, the index files each holds, and the feature files a run of
// each finds.
func (s *projectService) foldersOf(files []string) (byPath map[string]*model.Folder, indexes, features map[string][]string) {
	byPath = map[string]*model.Folder{"": {}}
	indexes = map[string][]string{}
	values := map[string][]string{}
	direct := map[string][]string{}
	for _, file := range files {
		for p := path.Dir(file); p != "."; p = path.Dir(p) {
			if _, ok := byPath[p]; ok {
				break
			}
			byPath[p] = &model.Folder{Path: p}
		}
		folder := folderOf(file)
		switch name := path.Base(file); {
		case path.Ext(name) == execmodel.FeatureExtension:
			direct[folder] = append(direct[folder], file)
		case slices.Contains(indexFiles, name):
			indexes[folder] = append(indexes[folder], name)
		case slices.Contains(valuesFiles, name):
			values[folder] = append(values[folder], name)
		}
	}
	for p, f := range byPath {
		f.Index = len(indexes[p]) > 0
		f.IndexFile, f.ValuesFile = firstOf(indexFiles, indexes[p]), firstOf(valuesFiles, values[p])
	}
	return byPath, indexes, s.runFeatures(direct)
}

// direct holds the feature files directly in each folder; a folder has those of its folders one level down that are
// not hidden as well, as a run of it finds them.
func (s *projectService) runFeatures(direct map[string][]string) map[string][]string {
	all := map[string][]string{}
	for p, files := range direct {
		all[p] = append(all[p], files...)
		if p != "" && !isHidden(path.Base(p)) {
			all[folderOf(p)] = append(all[folderOf(p)], files...)
		}
	}
	return all
}

// The scenarios of the feature file at commit, each outline row as one; none when it cannot be read.
// shortcut: one git process per feature file, their blobs already fetched together; batch with cat-file --batch if a
// repository with thousands of feature files browses slowly.
func (s *projectService) countScenarios(ctx context.Context, dir, commit, file string) int {
	data, err := s.git.Show(ctx, dir, commit, file)
	if err != nil || len(data) > maxFileBytes {
		return 0
	}
	n := 0
	newID := func() string { n++; return strconv.Itoa(n) }
	doc, err := gherkin.ParseGherkinDocument(bytes.NewReader(data), newID)
	if err != nil {
		return 0
	}
	return len(gherkin.Pickles(*doc, file, newID))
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
	f.NumberOfParameters, f.NumberOfTypes = len(index.Parameters), len(index.Types)
}

// A Git project's clone is read at its HEAD under the clone's lock, which Open releases before it returns (a Create
// holds the source while Checkout takes the lock). A local project's folder is read in place.
func (s *projectService) Open(ctx context.Context, name, commit string) (*execservice.ProjectSource, error) {
	e, err := s.lookup(name)
	if err != nil {
		return nil, err
	}
	if e.Kind != execmodel.ProjectKindGit {
		return s.source(name)
	}
	var src *execservice.ProjectSource
	err = s.underLock(ctx, e.Path, func() error {
		opened, err := s.source(name)
		if err != nil {
			return err
		}
		head, err := s.git.Head(ctx, e.Path)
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
	e, err := s.lookup(name)
	if err != nil {
		return nil, err
	}
	if e.Kind != execmodel.ProjectKindGit {
		return s.source(name)
	}
	worktree := filepath.Join(dir, "worktree")
	err = s.underLock(ctx, e.Path, func() (err error) {
		if commit == "" {
			if commit, err = s.git.Head(ctx, e.Path); err != nil {
				return err
			}
		}
		return s.git.AddWorktree(ctx, e.Path, worktree, commit)
	})
	if err != nil {
		return nil, err
	}
	e.Commit = commit
	return s.sourceAt(e, worktree, nil)
}

// The project's folder, or a Git project's sub-path, read in place; the caller closes it.
func (s *projectService) source(name string) (*execservice.ProjectSource, error) {
	projects, err := s.openProjects()
	if err != nil {
		return nil, err
	}
	defer func() { _ = projects.Close() }()
	e, err := s.entry(projects, name)
	if err != nil {
		return nil, err
	}
	return s.sourceIn(projects, e)
}

// e's folder is opened again through the projects root, never by its path, so that a link swapped in stays inside.
func (s *projectService) sourceIn(projects *os.Root, e entry) (*execservice.ProjectSource, error) {
	dir, err := projects.OpenRoot(e.Name)
	if err != nil {
		return nil, fmt.Errorf("%w: %w", execservice.ErrProjectNotFound, err)
	}
	defer func() { _ = dir.Close() }()
	return s.describe(e, dir, nil)
}

// The project read from dir, a clone or a worktree of it; release runs when it cannot be read, else on Close.
func (s *projectService) sourceAt(e entry, dir string, release func() error) (*execservice.ProjectSource, error) {
	base, err := os.OpenRoot(dir)
	if err == nil {
		defer func() { _ = base.Close() }()
		var src *execservice.ProjectSource
		if src, err = s.describe(e, base, release); err == nil {
			return src, nil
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

// Fetches ref and resets dir to it; ErrSubPathNotFound, with no reset, unless sub is "" or a folder at the commit.
func (s *projectService) resetTo(ctx context.Context, dir, ref, sub string) (string, error) {
	commit, err := s.git.Fetch(ctx, dir, ref)
	if err != nil {
		return "", err
	}
	if sub != "" {
		files, err := s.git.ListFiles(ctx, dir, commit)
		if err != nil {
			return "", err
		}
		if !slices.ContainsFunc(files, func(f string) bool { return strings.HasPrefix(f, sub+"/") }) {
			return "", fmt.Errorf("%w: %s", ErrSubPathNotFound, sub)
		}
	}
	return commit, s.git.Reset(ctx, dir, commit)
}

func (s *projectService) projectsDir() string {
	return filepath.Join(s.cfg.Home, "projects")
}

// The caller closes it. execservice.ErrProjectNotFound when home has no projects folder.
func (s *projectService) openProjects() (*os.Root, error) {
	root, err := os.OpenRoot(s.projectsDir())
	if errors.Is(err, fs.ErrNotExist) {
		return nil, execservice.ErrProjectNotFound
	}
	if err != nil {
		return nil, fmt.Errorf("project: open %s: %w", s.projectsDir(), err)
	}
	return root, nil
}

// A folder of <home>/projects as its name and marker say; nothing read from its index.
type entry struct {
	execmodel.Project
	marker git.Marker // zero for a local project
}

func (s *projectService) lookup(name string) (entry, error) {
	projects, err := s.openProjects()
	if err != nil {
		return entry{}, err
	}
	defer func() { _ = projects.Close() }()
	return s.entry(projects, name)
}

// e read through base, the project's folder, a clone or a worktree of it: its sub-path, index and values, with the
// marker's description and tags over the index's and its values over the values file's.
func (s *projectService) describe(e entry, base *os.Root, release func() error) (*execservice.ProjectSource, error) {
	sub := "."
	if e.SubPath != "" {
		sub = filepath.FromSlash(e.SubPath)
	}
	content, err := base.OpenRoot(sub)
	if err != nil {
		return nil, fmt.Errorf("project: open %s: %w", e.Name, err)
	}
	p := e.Project
	s.decode.describe(content, s.cfg.Types, &p)
	if e.marker.Description != "" {
		p.Description = e.marker.Description
	}
	if len(e.marker.Tags) > 0 {
		p.Tags = e.marker.Tags
	}
	if len(e.marker.Values) > 0 {
		p.Values = maps.Clone(p.Values)
		if p.Values == nil {
			p.Values = map[string]string{}
		}
		maps.Copy(p.Values, e.marker.Values)
		p.WebValues = slices.Sorted(maps.Keys(e.marker.Values))
	}
	return execservice.NewProjectSource(p, content, release), nil
}

func (s *projectService) summary(projects *os.Root, e entry) (model.Summary, error) {
	src, err := s.sourceIn(projects, e)
	if err != nil {
		return model.Summary{}, err
	}
	defer func() { _ = src.Close() }()
	n, err := countFeatures(src.Root)
	if err != nil {
		return model.Summary{}, err
	}
	addedAt := e.marker.AddedAt
	if e.Kind == execmodel.ProjectKindLocal {
		info, err := src.Root.Stat(".")
		if err != nil {
			return model.Summary{}, fmt.Errorf("project: stat %s: %w", e.Name, err)
		}
		addedAt = info.ModTime().UTC()
	}
	return model.Summary{Project: src.Project, NumberOfFeatures: n, AddedAt: addedAt}, nil
}

// A name that is not a project is execservice.ErrProjectNotFound: a path, a hidden folder, a file, a link out, a
// folder with neither a marker nor an index.
func (s *projectService) entry(projects *os.Root, name string) (entry, error) {
	// The exact entry: a case-insensitive filesystem opens "ALPHA" as alpha, which the scheduler and the store key apart.
	if entries, _ := fs.ReadDir(projects.FS(), "."); !slices.ContainsFunc(entries, func(e fs.DirEntry) bool { return e.Name() == name }) {
		return entry{}, execservice.ErrProjectNotFound
	}
	return s.listedEntry(projects, name)
}

// entry for a name read from the projects root's listing, which is already the exact on-disk name.
func (s *projectService) listedEntry(projects *os.Root, name string) (entry, error) {
	if !pkgfs.IsName(name) || isHidden(name) {
		return entry{}, execservice.ErrProjectNotFound
	}
	dir, err := projects.OpenRoot(name)
	if err != nil {
		return entry{}, fmt.Errorf("%w: %w", execservice.ErrProjectNotFound, err)
	}
	defer func() { _ = dir.Close() }()
	marker, err := readMarker(dir)
	if err != nil {
		return entry{}, err
	}
	e := entry{Project: execmodel.Project{Name: name, Kind: execmodel.ProjectKindLocal, Path: filepath.Join(s.projectsDir(), name)}}
	if marker == nil {
		if file, _ := findOne(dir, indexFiles); file == "" {
			return entry{}, execservice.ErrProjectNotFound
		}
		return e, nil
	}
	e.Kind, e.URI, e.Ref, e.SubPath, e.marker = execmodel.ProjectKindGit, marker.URI, marker.Ref, marker.SubPath, *marker
	return e, nil
}
