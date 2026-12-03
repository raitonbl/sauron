package scheduler

import (
	"fmt"
	"sync"

	"github.com/raitonbl/sauron/cli/internal/execution/service"
)

// Takes the project's lock and returns its unlock.
func (s *scheduler) lockProject(project string) func() {
	s.mu.Lock()
	l, ok := s.projectLocks[project]
	if !ok {
		l = &sync.Mutex{}
		s.projectLocks[project] = l
	}
	s.mu.Unlock()
	l.Lock()
	return l.Unlock
}

// then may be nil; it runs under the project's lock only, so it may take its time; no Schedule of the project registers meanwhile.
func (s *scheduler) RemoveProject(project string, then func() error) error {
	defer s.lockProject(project)()
	if err := s.removeExecutionsOf(project); err != nil {
		return err
	}
	if s.store != nil {
		if err := s.store.DeleteProject(project); err != nil {
			return fmt.Errorf("scheduler: %w", err)
		}
	}
	if then == nil {
		return nil
	}
	return then()
}

// Removes nothing while one of them is unfinished.
func (s *scheduler) removeExecutionsOf(project string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.stopping {
		return service.ErrShuttingDown
	}
	var finished []*execution
	for _, e := range s.executions {
		snapshot := e.readSnapshot()
		if snapshot.Project != project {
			continue
		}
		if !snapshot.State.Finished() {
			return service.ErrProjectRunning
		}
		finished = append(finished, e)
	}
	for _, e := range finished {
		if err := s.removeLocked(e); err != nil {
			return err
		}
	}
	return nil
}
