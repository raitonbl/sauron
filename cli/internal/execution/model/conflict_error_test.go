package model

import (
	"errors"
	"fmt"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestConflictError(t *testing.T) {
	// Arrange
	errTaken := errors.New("name taken")
	other := errors.New("stat /r: permission denied")
	err := error(&ConflictError{Conflicts: []error{errTaken, other}})

	// Act
	var conflict *ConflictError
	found := errors.As(fmt.Errorf("run: %w", err), &conflict)

	// Assert
	assert.EqualError(t, err, "name taken\nstat /r: permission denied")
	require.ErrorIs(t, err, errTaken)
	require.ErrorIs(t, err, other)
	require.True(t, found)
	assert.Len(t, conflict.Conflicts, 2)
}
