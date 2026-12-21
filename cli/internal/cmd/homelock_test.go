package cmd

import (
	"os"
	"path/filepath"
	"strconv"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestLockHome(t *testing.T) {
	t.Run("one writer at a time", func(t *testing.T) {
		// Arrange
		home := t.TempDir()
		lock, err := lockHome(home, "serve")
		require.NoError(t, err)

		// Act
		_, err = lockHome(home, "run")

		// Assert
		var held *HomeLockedError
		require.ErrorAs(t, err, &held)
		assert.Equal(t, os.Getpid(), held.PID)
		assert.Equal(t, "Sauron home is in use by `sauron serve` (pid "+strconv.Itoa(os.Getpid())+")", err.Error())
		require.NoError(t, lock.release())
		again, err := lockHome(home, "run")
		require.NoError(t, err)
		require.NoError(t, again.release())
		assert.NoFileExists(t, filepath.Join(home, homeLockFile))
	})
	for name, content := range map[string]string{"a gone process": "2147483646 run\n", "no pid": "garbage\n"} {
		t.Run("the lock of "+name+" is free", func(t *testing.T) {
			// Arrange
			home := t.TempDir()
			require.NoError(t, os.WriteFile(filepath.Join(home, homeLockFile), []byte(content), 0o600))

			// Act
			lock, err := lockHome(home, "serve")

			// Assert
			require.NoError(t, err)
			require.NoError(t, lock.release())
		})
	}
	t.Run("a release leaves a lock another process took over", func(t *testing.T) {
		// Arrange
		home := t.TempDir()
		lock, err := lockHome(home, "serve")
		require.NoError(t, err)
		other := []byte(strconv.Itoa(os.Getppid()) + " run\n")
		require.NoError(t, os.WriteFile(filepath.Join(home, homeLockFile), other, 0o600))

		// Act
		err = lock.release()

		// Assert
		require.NoError(t, err)
		got, err := os.ReadFile(filepath.Join(home, homeLockFile))
		require.NoError(t, err)
		assert.Equal(t, other, got)
	})
}
