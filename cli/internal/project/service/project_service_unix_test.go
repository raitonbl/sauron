//go:build unix

package service

import (
	"os"
	"path/filepath"
	"syscall"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestProjectServiceReadFileRefusesAFIFO(t *testing.T) {
	// Arrange
	home := arrangeProjects(t)
	require.NoError(t, syscall.Mkfifo(filepath.Join(home, "projects", "alpha", "pipe.feature"), 0o600))
	s := newTestService(t, home, nil)
	done := make(chan error, 1)

	// Act
	go func() {
		_, err := s.ReadFile(t.Context(), "alpha", "", "pipe.feature")
		done <- err
	}()

	// Assert
	select {
	case err := <-done:
		assert.ErrorIs(t, err, os.ErrNotExist)
	case <-time.After(5 * time.Second):
		t.Fatal("reading a FIFO blocked")
	}
}
