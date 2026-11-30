package service

import (
	"errors"
	"fmt"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestConflictError(t *testing.T) {
	// Arrange
	other := errors.New("stat /r: permission denied")
	err := error(&ConflictError{Conflicts: []error{ErrNameTaken, ErrReportDirectoryInUse, other}})

	// Act
	var conflict *ConflictError
	found := errors.As(fmt.Errorf("run: %w", err), &conflict)

	// Assert
	assert.EqualError(t, err, "service: name used by a live execution\nservice: report directory used by a live execution\nstat /r: permission denied")
	require.ErrorIs(t, err, ErrNameTaken)
	require.ErrorIs(t, err, ErrReportDirectoryInUse)
	require.ErrorIs(t, err, other)
	require.True(t, found)
	assert.Len(t, conflict.Conflicts, 3)
}

func TestExecutionServiceErrors(t *testing.T) {
	tests := []struct {
		name string
		err  error
		want string
	}{
		{name: "not found", err: ErrExecutionNotFound, want: "service: no such execution"},
		{name: "name taken", err: ErrNameTaken, want: "service: name used by a live execution"},
		{name: "report directory in use", err: ErrReportDirectoryInUse, want: "service: report directory used by a live execution"},
		{name: "not finished", err: ErrExecutionNotFinished, want: "service: the execution has not finished"},
		{name: "already finished", err: ErrExecutionAlreadyFinished, want: "service: the execution has finished"},
		{name: "shutting down", err: ErrShuttingDown, want: "service: shutting down"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Act
			got := tt.err.Error()

			// Assert
			assert.Equal(t, tt.want, got)
		})
	}
}

func TestExecutionChangeKinds(t *testing.T) {
	// Act
	got := []ExecutionChangeKind{
		ExecutionCreated, ExecutionStateChanged, ExecutionCountsChanged,
		ExecutionDeleted, ScenarioStateChanged, ScenarioAttributeChanged,
	}

	// Assert
	assert.Equal(t, []ExecutionChangeKind{1, 2, 3, 4, 5, 6}, got)
}
