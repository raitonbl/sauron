// Package procgroup records the process groups a process started, so that it can kill them before
// it ends: a signal to the process never reaches a group of its own.
package procgroup

import (
	"sync"
	"syscall"
)

// The process groups running now, by the pid of their leader. The zero value is ready.
type Registry struct {
	mu   sync.Mutex
	pids map[int]struct{}
}

func (r *Registry) Register(pid int) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.pids == nil {
		r.pids = make(map[int]struct{})
	}
	r.pids[pid] = struct{}{}
}

func (r *Registry) Remove(pid int) {
	r.mu.Lock()
	defer r.mu.Unlock()
	delete(r.pids, pid)
}

func (r *Registry) Registered(pid int) bool {
	r.mu.Lock()
	defer r.mu.Unlock()
	_, ok := r.pids[pid]
	return ok
}

// Sends SIGKILL to every group still registered; a group already gone is no error.
func (r *Registry) KillAll() {
	r.mu.Lock()
	defer r.mu.Unlock()
	for pid := range r.pids {
		_ = syscall.Kill(-pid, syscall.SIGKILL)
	}
}
