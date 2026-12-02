// Package store keeps the web app's executions on disk, so they outlive the server.
package store

import (
	"errors"

	"github.com/raitonbl/sauron/cli/internal/execution/model"
)

// shortcut: the contract's stubs fail with it until the store is implemented.
var errNotImplemented = errors.New("store: not implemented")

// Keeps the web app's executions under <home>/executions/<project>/<execution-id>/: execution.json, report/ and,
// for a Git project, worktree/. One server per home is assumed: nothing locks across processes.
type Store struct{ dir string }

// dir is <home>/executions.
func New(dir string) *Store {
	return &Store{dir: dir}
}

// Makes the execution's folder and returns its path.
func (s *Store) Make(project, id string) (string, error) {
	return "", errNotImplemented
}

// Writes execution.json, replacing the last one atomically (a temporary file renamed over it).
func (s *Store) Save(r Record) error {
	return errNotImplemented
}

// Reads every record. A folder with no execution.json (a crash before its first Save) is deleted. A record that
// cannot be read is left on disk and named in the error, which joins them; the readable records still come back.
func (s *Store) Load() ([]Record, error) {
	return nil, errNotImplemented
}

// Deletes the execution's folder, worktree included; the clone's stale worktree entry is pruned by its next fetch.
func (s *Store) Delete(project, id string) error {
	return errNotImplemented
}

// Deletes <home>/executions/<project>.
func (s *Store) DeleteProject(project string) error {
	return errNotImplemented
}

type Record struct {
	Execution model.ExecutionSnapshot `json:"execution"`
	// The fold at the last save: empty for an execution that never finished.
	Run *model.RunState `json:"run"`
}
