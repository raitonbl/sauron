//go:build unix

package usecase

import (
	"path/filepath"
	"syscall"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/raitonbl/sauron/cli/internal/app/config"
)

func TestValidateUseCaseReportsAParametersFIFO(t *testing.T) {
	// Arrange
	dir := t.TempDir()
	writeFiles(t, dir, map[string]string{"suite/deploy.feature": "Feature: Deploy\n  Scenario: S\n    Given a\n"})
	require.NoError(t, syscall.Mkfifo(filepath.Join(dir, "suite", "parameters.yaml"), 0o600))
	discovery, parser := featureServices(t)
	uc := newValidateUseCase(parser, discovery, catalogOf(nil), new(config.SecretMask), config.Configuration{})
	done := make(chan *ValidateResult, 1)

	// Act
	go func() {
		got, _ := uc.Execute(t.Context(), ValidateRequest{Path: filepath.Join(dir, "suite")})
		done <- got
	}()

	// Assert
	select {
	case got := <-done:
		require.NotNil(t, got)
		require.Len(t, got.Feature, 2)
		assert.Equal(t, ValidateFeature{Path: "suite/parameters.yaml", Problem: []ValidateProblem{{Type: problemInvalidParams, Reason: "not a regular file"}}, Selected: true}, got.Feature[1])
	case <-time.After(5 * time.Second):
		t.Fatal("reading a FIFO blocked")
	}
}
