package workflow

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestValidPattern(t *testing.T) {
	tests := []struct {
		pattern string
		wantErr error
	}{
		{pattern: "build"},
		{pattern: "release/*-v?"},
		{pattern: "release/[0-9]", wantErr: ErrUnsupportedPattern},
		{pattern: `a\*`, wantErr: ErrUnsupportedPattern},
	}
	for _, tt := range tests {
		t.Run(tt.pattern, func(t *testing.T) {
			// Arrange
			pattern := tt.pattern

			// Act
			err := ValidPattern(pattern)

			// Assert
			require.ErrorIs(t, err, tt.wantErr)
		})
	}
}

func TestMatches(t *testing.T) {
	tests := []struct {
		pattern string
		name    string
		want    bool
	}{
		{"build", "build", true},
		{"build", "build-template", false},
		{"build*", "build-template", true},
		{"deploy *", "deploy main/feature", true},
		{"v?", "v1", true},
		{"v?", "v12", false},
		{"a.b", "axb", false},
		{"(x)+", "(x)+", true},
	}
	for _, tt := range tests {
		t.Run(tt.pattern+" "+tt.name, func(t *testing.T) {
			// Arrange
			pattern, name := tt.pattern, tt.name

			// Act
			got := Matches(pattern, name)

			// Assert
			assert.Equal(t, tt.want, got)
		})
	}
}
