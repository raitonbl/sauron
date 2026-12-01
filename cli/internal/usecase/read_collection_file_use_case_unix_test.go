//go:build unix

package usecase

import (
	"path/filepath"
	"syscall"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/raitonbl/sauron/cli/internal/app/config"
)

func TestReadCollectionFileUseCaseRefusesAFIFO(t *testing.T) {
	// Arrange
	dir := t.TempDir()
	writeFiles(t, dir, map[string]string{"features/deploy.feature": "Feature: Deploy\n"})
	require.NoError(t, syscall.Mkfifo(filepath.Join(dir, "features", "pipe.feature"), 0o600))
	uc := newReadCollectionFileUseCase(&config.SecretMask{}, config.Configuration{Web: config.Web{WorkDirectory: dir}})
	done := make(chan error, 1)

	// Act
	go func() {
		_, err := uc.Execute(t.Context(), ReadCollectionFileRequest{Collection: "features", Path: "pipe.feature"})
		done <- err
	}()

	// Assert
	select {
	case err := <-done:
		requireRefusal(t, err, ErrorKindNotFound)
	case <-time.After(5 * time.Second):
		t.Fatal("reading a FIFO blocked")
	}
}
