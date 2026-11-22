package state

import (
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/delfimarime/hecate/plugin-sdk/scenario"
)

func TestStateWrites(t *testing.T) {
	ref := scenario.GitRef{Branch: "main", SHA: "abc"}
	workflow := scenario.Workflow{ID: "42", URL: "https://ci/42"}
	tests := []struct {
		name    string
		open    bool
		write   func(*State) error
		wantErr error
		wantMsg string
	}{
		{name: "a value, while a step runs", open: true, write: func(s *State) error { return s.Set("version", "1.0") }},
		{name: "a value, once sealed", write: func(s *State) error { return s.Set("version", "1.0") }, wantErr: scenario.ErrStateSealed},
		{name: "an unset, once sealed", write: func(s *State) error { return s.Unset("version") }, wantErr: scenario.ErrStateSealed},
		{name: "a Git ref, once sealed", write: func(s *State) error { return s.WithGitRef(ref) }, wantErr: scenario.ErrStateSealed},
		{name: "a Git ref, while a step runs", open: true, write: func(s *State) error { return s.WithGitRef(ref) }},
		{name: "a workflow, once sealed", write: func(s *State) error { return s.WithWorkflow(workflow) }, wantErr: scenario.ErrStateSealed},
		{name: "a workflow, while a step runs", open: true, write: func(s *State) error { return s.WithWorkflow(workflow) }},
		{name: "a key that is not a name", open: true, write: func(s *State) error { return s.Set("my-key", "x") }, wantErr: scenario.ErrKey},
		{name: "a value of no placeholder's type", open: true, write: func(s *State) error { return s.Set("m", map[string]any{}) }, wantMsg: "is not a placeholder's value"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Arrange
			s := New()
			require.NoError(t, s.Open())
			if !tt.open {
				s.Seal()
			}

			// Act
			err := tt.write(s)

			// Assert
			if tt.wantMsg != "" {
				assert.ErrorContains(t, err, tt.wantMsg)
				return
			}
			assert.ErrorIs(t, err, tt.wantErr)
		})
	}
}

func TestStateValues(t *testing.T) {
	tests := []struct {
		name    string
		writes  func(*State)
		key     string
		out     func() any
		want    any
		wantErr error
	}{
		{
			name:   "the last value set wins",
			writes: func(s *State) { _ = s.Set("v", "1"); _ = s.Set("v", "2") },
			key:    "v", out: func() any { return new(string) }, want: "2",
		},
		{
			name:   "to the pointer's type",
			writes: func(s *State) { _ = s.Set("n", 3) },
			key:    "n", out: func() any { return new(int) }, want: 3,
		},
		{
			name:   "a duration",
			writes: func(s *State) { _ = s.Set("d", time.Minute) },
			key:    "d", out: func() any { return new(time.Duration) }, want: time.Minute,
		},
		{
			name:   "unset",
			writes: func(s *State) { _ = s.Set("v", "1"); _ = s.Unset("v") },
			key:    "v", out: func() any { return new(string) }, wantErr: scenario.ErrNoValue,
		},
		{
			name:   "never set",
			writes: func(*State) {},
			key:    "v", out: func() any { return new(string) }, wantErr: scenario.ErrNoValue,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Arrange
			s := New()
			require.NoError(t, s.Open())
			tt.writes(s)
			out := tt.out()

			// Act
			err := s.Get(tt.key, out)

			// Assert
			if tt.wantErr != nil {
				assert.ErrorIs(t, err, tt.wantErr)
				return
			}
			require.NoError(t, err)
			assert.Equal(t, tt.want, reflectElem(out))
		})
	}
}

func reflectElem(p any) any {
	switch v := p.(type) {
	case *string:
		return *v
	case *int:
		return *v
	case *time.Duration:
		return *v
	}
	return nil
}

func TestStateListsAreCopied(t *testing.T) {
	// Arrange
	s := New()
	require.NoError(t, s.Open())
	ports := []int64{80, 443}
	require.NoError(t, s.Set("ports", ports))
	ports[0] = 1

	// Act
	snapshot := s.Snapshot()

	// Assert
	assert.Equal(t, map[string]any{"ports": []int64{80, 443}}, snapshot)
	snapshot["ports"].([]int64)[0] = 2 //nolint:forcetypeassert // set above
	var got []int64
	require.NoError(t, s.Get("ports", &got))
	assert.Equal(t, []int64{80, 443}, got)
}

func TestStateReads(t *testing.T) {
	// Arrange
	s := New()
	ref := scenario.GitRef{Branch: "main", MergeRequest: scenario.MergeRequest{ID: 4, URL: "https://git/mr/4"}}
	workflow := scenario.Workflow{ID: "42", URL: "https://ci/42"}
	_, refBefore := s.GitRef()
	_, workflowBefore := s.Workflow()
	require.NoError(t, s.Open())
	require.NoError(t, s.WithGitRef(ref))
	require.NoError(t, s.WithWorkflow(workflow))

	// Act
	gotRef, refAfter := s.GitRef()
	gotWorkflow, workflowAfter := s.Workflow()

	// Assert
	assert.False(t, refBefore)
	assert.False(t, workflowBefore)
	assert.True(t, refAfter)
	assert.True(t, workflowAfter)
	assert.Equal(t, ref, gotRef)
	assert.Equal(t, workflow, gotWorkflow)
}
