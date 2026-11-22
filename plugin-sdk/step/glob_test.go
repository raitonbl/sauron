package step

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestParseGlob(t *testing.T) {
	tests := []struct {
		text    string
		wantErr error
	}{
		{text: "build"},
		{text: "release/*-v?"},
		{text: ""},
		{text: "release/[0-9]", wantErr: ErrUnsupportedGlob},
		{text: "release/0-9]", wantErr: ErrUnsupportedGlob},
		{text: `a\*`, wantErr: ErrUnsupportedGlob},
	}
	for _, tt := range tests {
		t.Run(tt.text, func(t *testing.T) {
			// Act
			got, err := ParseGlob(tt.text)

			// Assert
			if tt.wantErr != nil {
				require.ErrorIs(t, err, tt.wantErr)
				return
			}
			require.NoError(t, err)
			assert.Equal(t, tt.text, got.String())
		})
	}
}

func TestGlobMatch(t *testing.T) {
	tests := []struct {
		glob string
		name string
		want bool
	}{
		{"build", "build", true},
		{"build", "build-template", false},
		{"build*", "build-template", true},
		{"build*", "build", true},
		{"deploy *", "deploy main/feature", true},
		{"*/fix", "a/b/fix", true},
		{"*/fix", "a/b/fixed", false},
		{"a*b*c", "aXbYbZc", true},
		{"a*b*c", "aXbYbZ", false},
		{"**", "", true},
		{"v?", "v1", true},
		{"v?", "v12", false},
		{"v?", "v", false},
		{"?", "é", true},
		{"a.b", "axb", false},
		{"(x)+", "(x)+", true},
		{"", "", true},
		{"", "x", false},
	}
	for _, tt := range tests {
		t.Run(tt.glob+" "+tt.name, func(t *testing.T) {
			// Arrange
			g, err := ParseGlob(tt.glob)
			require.NoError(t, err)

			// Act
			got := g.Match(tt.name)

			// Assert
			assert.Equal(t, tt.want, got)
		})
	}
}

func TestGlobText(t *testing.T) {
	tests := []struct {
		name    string
		text    string
		wantErr error
	}{
		{name: "round trip", text: "release/*"},
		{name: "unsupported", text: "release/[ab]", wantErr: ErrUnsupportedGlob},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Arrange
			var g Glob

			// Act
			err := g.UnmarshalText([]byte(tt.text))

			// Assert
			if tt.wantErr != nil {
				require.ErrorIs(t, err, tt.wantErr)
				assert.Equal(t, Glob{}, g)
				return
			}
			require.NoError(t, err)
			text, err := g.MarshalText()
			require.NoError(t, err)
			assert.Equal(t, tt.text, string(text))
		})
	}
}
