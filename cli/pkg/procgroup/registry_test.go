package procgroup

import (
	"errors"
	"os"
	"syscall"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestRegistryKillAll(t *testing.T) {
	tests := []struct {
		name     string
		register func(r *Registry, pid int)
		wantGone bool
	}{
		{name: "a group registered and running", register: func(r *Registry, pid int) { r.Register(pid) }, wantGone: true},
		{name: "a group already gone", register: func(r *Registry, pid int) { r.Register(pid); killGroup(t, pid) }, wantGone: true},
		{name: "a group removed", register: func(r *Registry, pid int) { r.Register(pid); r.Remove(pid) }, wantGone: false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Arrange
			var r Registry
			pid := startGroup(t)
			tt.register(&r, pid)

			// Act
			r.KillAll()

			// Assert
			assert.Equal(t, tt.wantGone, groupGoneWithin(pid, time.Second))
		})
	}
}

func TestRegistryRegistered(t *testing.T) {
	tests := []struct {
		name     string
		register func(r *Registry)
		want     bool
	}{
		{name: "the zero value", register: func(*Registry) {}, want: false},
		{name: "a group registered", register: func(r *Registry) { r.Register(1) }, want: true},
		{name: "a group removed", register: func(r *Registry) { r.Register(1); r.Remove(1) }, want: false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Arrange
			var r Registry
			tt.register(&r)

			// Act
			got := r.Registered(1)

			// Assert
			assert.Equal(t, tt.want, got)
		})
	}
}

// Starts a program that ignores SIGTERM in a process group of its own, and kills that group when
// the test ends.
func startGroup(t *testing.T) int {
	t.Helper()
	// os.StartProcess, not os/exec: only the step runner and the browser opener may import it.
	p, err := os.StartProcess("/bin/sh", []string{"sh", "-c", `trap "" TERM; exec sleep 60`}, &os.ProcAttr{Sys: &syscall.SysProcAttr{Setpgid: true}})
	require.NoError(t, err)
	done := make(chan struct{})
	go func() {
		_, _ = p.Wait()
		close(done)
	}()
	t.Cleanup(func() {
		_ = syscall.Kill(-p.Pid, syscall.SIGKILL)
		<-done
	})
	return p.Pid
}

func killGroup(t *testing.T, pid int) {
	t.Helper()
	require.NoError(t, syscall.Kill(-pid, syscall.SIGKILL))
	require.Eventually(t, func() bool { return groupGone(pid) }, 5*time.Second, 10*time.Millisecond)
}

// The test's own reaper waits for the leader, so a gone group is ESRCH, not a zombie.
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
