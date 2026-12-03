package scheduler

import (
	"context"
	"fmt"
	"time"

	"go.uber.org/zap"

	"github.com/raitonbl/sauron/cli/internal/execution/model"
	"github.com/raitonbl/sauron/cli/internal/execution/service/store"
)

// Removes the finished executions of the projects of that store.Expired names, then purges their folders, and any
// a crash or a refused Schedule left, after the unlock.
func (s *scheduler) prune(of func(project string) bool) {
	s.mu.Lock()
	var snapshots []model.ExecutionSnapshot
	for _, e := range s.executions {
		if snapshot := e.readSnapshot(); of(snapshot.Project) {
			snapshots = append(snapshots, snapshot)
		}
	}
	for _, id := range store.Expired(snapshots, s.cache, s.now()) {
		if err := s.removeLocked(s.executions[id]); err != nil {
			s.logger.Warn("prune an execution", zap.String("execution.id", id), zap.Error(err))
		}
	}
	s.mu.Unlock()
	s.purge()
}

func everyProject(string) bool { return true }

// The server's start hook: the kept executions come back, interrupted ones errored, then every project is pruned
// and the hourly sweep starts. A store that cannot be read whole is logged; what it read is kept.
func (s *scheduler) start(context.Context) error {
	records, err := s.store.Recover(s.now().UTC())
	if err != nil {
		s.logger.Warn("recover the kept executions", zap.Error(err))
	}
	s.mu.Lock()
	for _, r := range records {
		s.executions[r.Execution.ID] = s.recovered(r)
	}
	s.mu.Unlock()
	s.prune(everyProject)
	if err := s.submitToAppPondPool(s.sweep); err != nil {
		return fmt.Errorf("scheduler: start the hourly prune: %w", err)
	}
	return nil
}

// A finished execution as its record left it.
func (s *scheduler) recovered(r store.Record) *execution {
	e := s.newExecution(r.Execution, func() {})
	if r.Run != nil {
		e.runState = *r.Run
		e.runStarted = r.Run.State != ""
	}
	close(e.done)
	return e
}

func (s *scheduler) sweep() {
	ticker := time.NewTicker(sweepInterval)
	defer ticker.Stop()
	for {
		select {
		case <-ticker.C:
			s.prune(everyProject)
		case <-s.sweepStopped:
			return
		}
	}
}
