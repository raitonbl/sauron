package undo

import (
	"context"
	"errors"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestStackRun(t *testing.T) {
	errBranch := errors.New("acme: delete branch")
	errMergeRequest := errors.New("acme: close merge request")
	tests := []struct {
		name     string
		failing  map[string]error
		wantRan  []string
		wantErrs []error
	}{
		{name: "the last created is undone first", wantRan: []string{"run", "merge request", "branch"}},
		{
			name:     "an undo that fails does not stop the others, and every error is kept",
			failing:  map[string]error{"merge request": errMergeRequest, "branch": errBranch},
			wantRan:  []string{"run", "merge request", "branch"},
			wantErrs: []error{errMergeRequest, errBranch},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Arrange
			var s Stack
			var ran []string
			for _, what := range []string{"branch", "merge request", "run"} {
				s.Push(func(context.Context) error {
					ran = append(ran, what)
					return tt.failing[what]
				})
			}

			// Act
			err := s.Run(t.Context())

			// Assert
			assert.Equal(t, tt.wantRan, ran)
			if tt.wantErrs == nil {
				require.NoError(t, err)
			}
			for _, want := range tt.wantErrs {
				assert.ErrorIs(t, err, want)
			}
		})
	}
}

func TestStackRunsEachUndoOnce(t *testing.T) {
	// Arrange
	var s Stack
	calls := 0
	s.Push(func(context.Context) error {
		calls++
		return nil
	})
	require.NoError(t, s.Run(t.Context()))

	// Act
	err := s.Run(t.Context())

	// Assert
	require.NoError(t, err)
	assert.Equal(t, 1, calls)
}

func TestStackRunPassesTheContext(t *testing.T) {
	// Arrange
	type key struct{}
	ctx := context.WithValue(t.Context(), key{}, "scenario")
	var s Stack
	var got any
	s.Push(func(ctx context.Context) error {
		got = ctx.Value(key{})
		return nil
	})

	// Act
	err := s.Run(ctx)

	// Assert
	require.NoError(t, err)
	assert.Equal(t, "scenario", got)
}
