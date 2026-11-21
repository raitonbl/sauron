package workflow

import (
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/delfimarime/hecate/cli/pkg/plugin"
)

func TestStateGet(t *testing.T) {
	type pipeline struct {
		ID   int64
		Name string
	}
	tests := []struct {
		name    string
		setup   func(plugin.State)
		want    pipeline
		wantErr error
	}{
		{name: "a stored value", setup: func(s plugin.State) { _ = s.Set("pipeline", pipeline{ID: 7, Name: "build"}) }, want: pipeline{ID: 7, Name: "build"}},
		{name: "the last value stored", setup: func(s plugin.State) { _ = s.Set("pipeline", pipeline{ID: 7}); _ = s.Set("pipeline", pipeline{ID: 8}) }, want: pipeline{ID: 8}},
		{name: "no value", setup: func(plugin.State) {}, wantErr: plugin.ErrNoValue},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Arrange
			s := NewState()
			tt.setup(s)

			// Act
			var got pipeline
			err := s.Get("pipeline", &got)

			// Assert
			require.ErrorIs(t, err, tt.wantErr)
			assert.Equal(t, tt.want, got)
		})
	}
}

func TestStateGetHandsBackACopy(t *testing.T) {
	// Arrange
	s := NewState()
	stored := map[string]int{"a": 1}
	require.NoError(t, s.Set("m", stored))
	stored["a"] = 2

	// Act
	var got map[string]int
	err := s.Get("m", &got)

	// Assert
	require.NoError(t, err)
	assert.Equal(t, map[string]int{"a": 1}, got)
}

func TestStateSetRejectsAValueItCannotEncode(t *testing.T) {
	// Arrange
	s := NewState()

	// Act
	err := s.Set("f", func() {})

	// Assert
	require.Error(t, err)
}

func TestStateGitRef(t *testing.T) {
	at := time.Date(2026, 11, 21, 10, 0, 0, 0, time.UTC)
	tests := []struct {
		name   string
		setup  func(plugin.State)
		want   plugin.GitRef
		wantOK bool
	}{
		{name: "nothing recorded", setup: func(plugin.State) {}},
		{
			name: "the last ref recorded",
			setup: func(s plugin.State) {
				_ = s.WithGitRef(plugin.GitRef{Branch: "develop"})
				_ = s.WithGitRef(plugin.GitRef{Branch: "develop", SHA: "abc", Event: plugin.EventPush, At: at})
			},
			want:   plugin.GitRef{Branch: "develop", SHA: "abc", Event: plugin.EventPush, At: at},
			wantOK: true,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Arrange
			s := NewState()
			tt.setup(s)

			// Act
			got, ok, err := s.GitRef()

			// Assert
			require.NoError(t, err)
			assert.Equal(t, tt.wantOK, ok)
			assert.Equal(t, tt.want, got)
		})
	}
}
