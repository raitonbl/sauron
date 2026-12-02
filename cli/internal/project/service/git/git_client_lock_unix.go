//go:build darwin || linux

package git

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"syscall"
	"time"
)

// How often a waiting Lock tries again: flock(2) cannot wait on a context.
const lockPoll = 50 * time.Millisecond

// Blocks until it holds the clone's lock, flock(2) on <dir>/.git/sauron.lock: around Fetch with Reset or
// AddWorktree, Add's marker write, RemoveWorktree and Remove. The command line and the server share it. Off darwin
// and linux it locks nothing.
func Lock(ctx context.Context, dir string) (unlock func() error, err error) {
	f, err := os.OpenFile(filepath.Join(dir, ".git", "sauron.lock"), os.O_CREATE|os.O_RDWR, 0o600)
	if err != nil {
		return nil, fmt.Errorf("git: lock: %w", err)
	}
	ticker := time.NewTicker(lockPoll)
	defer ticker.Stop()
	for {
		err := syscall.Flock(int(f.Fd()), syscall.LOCK_EX|syscall.LOCK_NB)
		if err == nil {
			// Closing the file releases the lock, also when the process dies.
			return f.Close, nil
		}
		if !errors.Is(err, syscall.EWOULDBLOCK) && !errors.Is(err, syscall.EINTR) {
			_ = f.Close()
			return nil, fmt.Errorf("git: lock: %w", err)
		}
		select {
		case <-ctx.Done():
			_ = f.Close()
			return nil, fmt.Errorf("git: lock: %w", ctx.Err())
		case <-ticker.C:
		}
	}
}
