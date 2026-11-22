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
				undo := func(context.Context) error {
					ran = append(ran, what)
					return tt.failing[what]
				}
				if what == "merge request" {
					s.PushMergeRequest(undo)
					continue
				}
				s.Push(undo)
			}

			// Act
			err := s.Run(t.Context(), Options{MergeRequests: true})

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
	require.NoError(t, s.Run(t.Context(), Options{MergeRequests: true}))

	// Act
	err := s.Run(t.Context(), Options{MergeRequests: true})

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
	err := s.Run(ctx, Options{})

	// Assert
	require.NoError(t, err)
	assert.Equal(t, "scenario", got)
}

func TestStackRunOptions(t *testing.T) {
	tests := []struct {
		name    string
		options Options
		wantRan []string
	}{
		{name: "merge requests are closed when asked", options: Options{MergeRequests: true}, wantRan: []string{"run", "merge request", "branch"}},
		{name: "merge requests are left alone otherwise, the rest is undone", options: Options{}, wantRan: []string{"run", "branch"}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Arrange
			var s Stack
			var ran []string
			record := func(what string) func(context.Context) error {
				return func(context.Context) error {
					ran = append(ran, what)
					return nil
				}
			}
			s.Push(record("branch"))
			s.PushMergeRequest(record("merge request"))
			s.Push(record("run"))

			// Act
			err := s.Run(t.Context(), tt.options)

			// Assert
			require.NoError(t, err)
			assert.Equal(t, tt.wantRan, ran)
		})
	}
}

func TestStackRunDropsTheMergeRequestsItSkipped(t *testing.T) {
	// Arrange
	var s Stack
	calls := 0
	s.PushMergeRequest(func(context.Context) error {
		calls++
		return nil
	})
	require.NoError(t, s.Run(t.Context(), Options{}))

	// Act
	err := s.Run(t.Context(), Options{MergeRequests: true})

	// Assert
	require.NoError(t, err)
	assert.Zero(t, calls)
}
