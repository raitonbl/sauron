package process

import (
	"errors"
	"os/exec"
	"syscall"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestGroupsKill(t *testing.T) {
	tests := []struct {
		name     string
		register func(g *Groups, pid int)
		wantGone bool
	}{
		{name: "a group registered and running", register: func(g *Groups, pid int) { g.add(pid) }, wantGone: true},
		{name: "a group already gone", register: func(g *Groups, pid int) { g.add(pid); killGroup(t, pid) }, wantGone: true},
		{name: "a group removed", register: func(g *Groups, pid int) { g.add(pid); g.remove(pid) }, wantGone: false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Arrange
			var g Groups
			pid := startGroup(t)
			tt.register(&g, pid)

			// Act
			g.Kill()

			// Assert
			assert.Equal(t, tt.wantGone, groupGoneWithin(pid, time.Second))
		})
	}
}

// startGroup starts a program that ignores SIGTERM in a process group of its own, and kills
// that group when the test ends.
func startGroup(t *testing.T) int {
	t.Helper()
	c := exec.Command("sh", "-c", `trap "" TERM; exec sleep 60`)
	c.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
	require.NoError(t, c.Start())
	done := make(chan struct{})
	go func() {
		_ = c.Wait()
		close(done)
	}()
	t.Cleanup(func() {
		_ = syscall.Kill(-c.Process.Pid, syscall.SIGKILL)
		<-done
	})
	return c.Process.Pid
}

func killGroup(t *testing.T, pid int) {
	t.Helper()
	require.NoError(t, syscall.Kill(-pid, syscall.SIGKILL))
	require.Eventually(t, func() bool { return groupGone(pid) }, 5*time.Second, 10*time.Millisecond)
}

// groupGoneWithin reports whether the group is gone within d. The test's own reaper waits
// for the leader, so a gone group is ESRCH, not a zombie.
func groupGoneWithin(pid int, d time.Duration) bool {
	deadline := time.Now().Add(d)
	for time.Now().Before(deadline) {
		if groupGone(pid) {
			return true
		}
		time.Sleep(10 * time.Millisecond)
	}
	return false
}

func groupGone(pid int) bool {
	return errors.Is(syscall.Kill(-pid, 0), syscall.ESRCH)
}

func (g *Groups) has(pid int) bool {
	g.mu.Lock()
	defer g.mu.Unlock()
	_, ok := g.pids[pid]
	return ok
}
