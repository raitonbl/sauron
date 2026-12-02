package service

import (
	"errors"
	"os"
	"testing"

	"github.com/raitonbl/sauron/cli/internal/execution/model"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestProjectSourceClose(t *testing.T) {
	// Arrange
	root, err := os.OpenRoot(t.TempDir())
	require.NoError(t, err)
	releaseErr := errors.New("release")
	calls := 0
	src := NewProjectSource(model.Project{Name: "smoke"}, root, func() error {
		calls++
		return releaseErr
	})

	// Act
	first := src.Close()
	second := src.Close()

	// Assert
	require.ErrorIs(t, first, releaseErr)
	assert.Equal(t, first, second)
	assert.Equal(t, 1, calls)
	_, statErr := root.Stat(".")
	assert.Error(t, statErr, "the root is closed")
}

func TestProjectSourceCloseWithoutRelease(t *testing.T) {
	// Arrange
	src := NewProjectSource(model.Project{}, nil, nil)

	// Act
	err := src.Close()

	// Assert
	assert.NoError(t, err)
}
