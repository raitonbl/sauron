package process

import (
	"sync"
	"syscall"
)

// Groups is the process groups of the steps running now, so that the process can kill them
// before it ends. The zero value is ready; one value is shared by every graph of the process.
type Groups struct {
	mu   sync.Mutex
	pids map[int]struct{}
}

func (g *Groups) add(pid int) {
	g.mu.Lock()
	defer g.mu.Unlock()
	if g.pids == nil {
		g.pids = make(map[int]struct{})
	}
	g.pids[pid] = struct{}{}
}

func (g *Groups) remove(pid int) {
	g.mu.Lock()
	defer g.mu.Unlock()
	delete(g.pids, pid)
}

// Kill sends SIGKILL to every group still running; a group already gone is no error.
func (g *Groups) Kill() {
	g.mu.Lock()
	defer g.mu.Unlock()
	for pid := range g.pids {
		_ = syscall.Kill(-pid, syscall.SIGKILL)
	}
}
