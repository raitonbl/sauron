// Package store keeps the web app's executions on disk, so they outlive the server.
package store

import (
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/raitonbl/sauron/cli/internal/execution/model"
	pkgfs "github.com/raitonbl/sauron/cli/pkg/fs"
)

const (
	recordFile        = "execution.json"
	deletedSuffix     = ".deleted"
	interruptedReason = "interrupted: Sauron stopped"
)

// Keeps the web app's executions under <home>/executions/<project>/<execution-id>/: execution.json, report/ and,
// for a Git project, worktree/. One server per home is assumed: nothing locks across processes.
type Store struct{ dir string }

// dir is <home>/executions.
func New(dir string) *Store {
	return &Store{dir: dir}
}

// Makes the execution's folder and returns its path.
func (s *Store) Make(project, id string) (string, error) {
	dir, err := s.executionDir(project, id)
	if err != nil {
		return "", err
	}
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return "", fmt.Errorf("store: %w", err)
	}
	return dir, nil
}

// Writes execution.json, replacing the last one atomically (a temporary file renamed over it). The folder must
// exist, so a save never brings back a deleted execution.
func (s *Store) Save(r Record) error {
	dir, err := s.executionDir(r.Execution.Project, r.Execution.ID)
	if err != nil {
		return err
	}
	content, err := json.Marshal(r)
	if err != nil {
		return fmt.Errorf("store: execution %s: %w", r.Execution.ID, err)
	}
	if err := pkgfs.WriteFileAtomic(filepath.Join(dir, recordFile), content, 0o600); err != nil {
		return fmt.Errorf("store: %w", err)
	}
	return nil
}

// Reads every record. A folder with no execution.json (a crash before its first Save) is deleted. A record that
// cannot be read is left on disk and named in the error, which joins them; the readable records still come back.
func (s *Store) Load() ([]Record, error) {
	projects, err := os.ReadDir(s.dir)
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("store: %w", err)
	}
	var records []Record
	var errs []error
	for _, p := range projects {
		if p.IsDir() {
			loaded, err := s.loadProject(p.Name())
			records = append(records, loaded...)
			errs = append(errs, err)
		}
	}
	return records, errors.Join(errs...)
}

func (s *Store) loadProject(project string) ([]Record, error) {
	ids, err := os.ReadDir(filepath.Join(s.dir, project))
	if err != nil {
		return nil, fmt.Errorf("store: %w", err)
	}
	var records []Record
	var errs []error
	for _, id := range ids {
		// A dot-folder is a deleted execution waiting for Purge.
		if !id.IsDir() || strings.HasPrefix(id.Name(), ".") {
			continue
		}
		r, err := s.read(project, id.Name())
		switch {
		case err != nil:
			errs = append(errs, err)
		case r.Execution.ID != "":
			records = append(records, r)
		default:
			if err := os.RemoveAll(filepath.Join(s.dir, project, id.Name())); err != nil {
				errs = append(errs, fmt.Errorf("store: %w", err))
			}
		}
	}
	return records, errors.Join(errs...)
}

// Loads every record, and saves each one not finished as ERRORED, interrupted, finished at now: a run never
// outlives the server that started it. The error is Load's, joined with any failed save.
func (s *Store) Recover(now time.Time) ([]Record, error) {
	records, err := s.Load()
	errs := []error{err}
	for i := range records {
		e := &records[i].Execution
		if e.State.Finished() {
			continue
		}
		e.State, e.Error, e.ErrorCode, e.CompletionDate = model.ExecutionStateErrored, interruptedReason, model.ExecutionErrorCodeInterrupted, now
		errs = append(errs, s.Save(records[i]))
	}
	return records, errors.Join(errs...)
}

// Renames the execution's folder to <project>/.<id>.deleted: it leaves the store at once, in O(1), and Purge frees
// its bytes, worktree included; the clone's stale worktree entry is pruned by its next fetch.
func (s *Store) Delete(project, id string) error {
	dir, err := s.executionDir(project, id)
	if err != nil {
		return err
	}
	if err := os.Rename(dir, filepath.Join(filepath.Dir(dir), "."+id+deletedSuffix)); err != nil && !errors.Is(err, fs.ErrNotExist) {
		return fmt.Errorf("store: %w", err)
	}
	return nil
}

// Removes every folder Delete renamed, in every project. It takes no lock: it runs beside Make, Save and
// DeleteProject, and a trash folder that is already gone is no error.
func (s *Store) Purge() error {
	projects, err := os.ReadDir(s.dir)
	if errors.Is(err, fs.ErrNotExist) {
		return nil
	}
	if err != nil {
		return fmt.Errorf("store: %w", err)
	}
	var errs []error
	for _, p := range projects {
		if p.IsDir() {
			errs = append(errs, s.purgeProject(p.Name()))
		}
	}
	return errors.Join(errs...)
}

func (s *Store) purgeProject(project string) error {
	entries, err := os.ReadDir(filepath.Join(s.dir, project))
	if errors.Is(err, fs.ErrNotExist) {
		return nil
	}
	if err != nil {
		return fmt.Errorf("store: %w", err)
	}
	var errs []error
	for _, e := range entries {
		if !strings.HasPrefix(e.Name(), ".") || !strings.HasSuffix(e.Name(), deletedSuffix) {
			continue
		}
		if err := os.RemoveAll(filepath.Join(s.dir, project, e.Name())); err != nil && !errors.Is(err, fs.ErrNotExist) {
			errs = append(errs, fmt.Errorf("store: %w", err))
		}
	}
	return errors.Join(errs...)
}

// Deletes <home>/executions/<project>.
func (s *Store) DeleteProject(project string) error {
	if err := checkName("project", project); err != nil {
		return err
	}
	if err := os.RemoveAll(filepath.Join(s.dir, project)); err != nil {
		return fmt.Errorf("store: %w", err)
	}
	return nil
}

// Reads one execution's record; the zero Record when the folder holds none.
func (s *Store) read(project, id string) (Record, error) {
	path := filepath.Join(s.dir, project, id, recordFile)
	content, err := os.ReadFile(path)
	if errors.Is(err, fs.ErrNotExist) {
		return Record{}, nil
	}
	if err != nil {
		return Record{}, fmt.Errorf("store: %w", err)
	}
	var r Record
	if err := json.Unmarshal(content, &r); err != nil {
		return Record{}, fmt.Errorf("store: %s: %w", path, err)
	}
	// Deleting by the record's project and id must never reach another execution's folder.
	if r.Execution.Project != project || r.Execution.ID != id {
		return Record{}, fmt.Errorf("store: %s: holds execution %s of project %q", path, r.Execution.ID, r.Execution.Project)
	}
	return r, nil
}

func (s *Store) executionDir(project, id string) (string, error) {
	if err := errors.Join(checkName("project", project), checkName("execution id", id)); err != nil {
		return "", err
	}
	return filepath.Join(s.dir, project, id), nil
}

// A project or an id names one folder directly in its parent, so no path made from it leaves the store.
func checkName(what, name string) error {
	if !pkgfs.IsName(name) {
		return fmt.Errorf("store: %s %q: not a folder name", what, name)
	}
	return nil
}

type Record struct {
	Execution model.ExecutionSnapshot `json:"execution"`
	// The fold at the last save: empty for an execution that never finished.
	Run *model.RunState `json:"run"`
}
