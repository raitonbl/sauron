//go:build darwin || linux

package git

import (
	"context"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestLock(t *testing.T) {
	tests := []struct {
		name    string
		held    bool
		release bool
		noGit   bool
		wantErr error
	}{
		{name: "takes a free lock"},
		{name: "waits for a held lock until the context ends", held: true, wantErr: context.DeadlineExceeded},
		{name: "takes a lock once it is released", held: true, release: true},
		{name: "fails without a .git folder", noGit: true, wantErr: os.ErrNotExist},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Arrange
			dir := t.TempDir()
			if !tt.noGit {
				require.NoError(t, os.Mkdir(filepath.Join(dir, ".git"), 0o750))
			}
			if tt.held {
				unlock, err := Lock(t.Context(), dir)
				require.NoError(t, err)
				if tt.release {
					require.NoError(t, unlock())
				} else {
					t.Cleanup(func() { _ = unlock() })
				}
			}
			ctx, cancel := context.WithTimeout(t.Context(), 3*lockPoll)
			defer cancel()

			// Act
			unlock, err := Lock(ctx, dir)

			// Assert
			if tt.wantErr != nil {
				assert.ErrorIs(t, err, tt.wantErr)
				return
			}
			require.NoError(t, err)
			assert.NoError(t, unlock())
		})
	}
}

func TestLockSerialisesTheHolders(t *testing.T) {
	// Arrange
	dir := t.TempDir()
	require.NoError(t, os.Mkdir(filepath.Join(dir, ".git"), 0o750))
	unlock, err := Lock(t.Context(), dir)
	require.NoError(t, err)
	released := make(chan time.Time, 1)
	time.AfterFunc(2*lockPoll, func() {
		released <- time.Now()
		_ = unlock()
	})

	// Act
	second, err := Lock(t.Context(), dir)

	// Assert
	require.NoError(t, err)
	assert.False(t, time.Now().Before(<-released), "the second holder got the lock before the first released it")
	assert.NoError(t, second())
}
