package cmd

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
)

// The file in Sauron's home that its one writer holds: the server for its whole life, or a run of a project in the
// command's own process. It holds the writer's pid and command.
const homeLockFile = "sauron.lock"

// Another process holds the home.
type HomeLockedError struct {
	PID     int
	Command string
}

func (e *HomeLockedError) Error() string {
	return fmt.Sprintf("Sauron home is in use by `sauron %s` (pid %d)", e.Command, e.PID)
}

type homeLock struct {
	path string
}

// Takes the home for command, or fails with a *HomeLockedError naming the process that holds it. A lock whose process
// is gone is free: it is taken over.
func lockHome(home, command string) (*homeLock, error) {
	if err := os.MkdirAll(home, 0o750); err != nil {
		return nil, fmt.Errorf("home: %w", err)
	}
	path := filepath.Join(home, homeLockFile)
	for range 2 {
		f, err := os.OpenFile(path, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o600)
		if err == nil {
			_, werr := fmt.Fprintf(f, "%d %s\n", os.Getpid(), command)
			if err := errors.Join(werr, f.Close()); err != nil {
				_ = os.Remove(path)
				return nil, fmt.Errorf("home lock: %w", err)
			}
			return &homeLock{path: path}, nil
		}
		if !errors.Is(err, fs.ErrExist) {
			return nil, fmt.Errorf("home lock: %w", err)
		}
		if held, ok := readHomeLock(path); ok && alive(held.PID) {
			return nil, held
		}
		// Its process is gone: the lock is stale.
		if err := os.Remove(path); err != nil && !errors.Is(err, fs.ErrNotExist) {
			return nil, fmt.Errorf("home lock: %w", err)
		}
	}
	return nil, fmt.Errorf("home lock: %s is taken and freed by another process", path)
}

// Frees the home, unless another process has since taken it over.
func (l *homeLock) release() error {
	if held, ok := readHomeLock(l.path); !ok || held.PID != os.Getpid() {
		return nil
	}
	if err := os.Remove(l.path); err != nil && !errors.Is(err, fs.ErrNotExist) {
		return fmt.Errorf("home lock: %w", err)
	}
	return nil
}

// Who holds the lock at path; false when it cannot be read or holds no pid.
func readHomeLock(path string) (*HomeLockedError, bool) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, false
	}
	pid, command, _ := strings.Cut(strings.TrimSpace(string(data)), " ")
	n, err := strconv.Atoi(pid)
	if err != nil || n <= 0 {
		return nil, false
	}
	return &HomeLockedError{PID: n, Command: command}, true
}

// Signal 0 checks the process without signalling it; EPERM means it lives under another user.
func alive(pid int) bool {
	err := syscall.Kill(pid, 0)
	return err == nil || errors.Is(err, syscall.EPERM)
}
