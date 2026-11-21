package workflow

import (
	"path"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestBranchMatching(t *testing.T) {
	tests := []struct {
		pattern string
		wantLen int
	}{
		{"release/*", len("release/") + suffixLength},
		{"hecate/*/fix", len("hecate//fix") + suffixLength},
		{"v?.?", len("v1.2")},
		{"feature-*-*", len("feature--") + 2*suffixLength},
		{"develop", len("develop")},
	}
	for _, tt := range tests {
		t.Run(tt.pattern, func(t *testing.T) {
			// Arrange
			pattern := tt.pattern

			// Act
			got, err := BranchMatching(pattern)

			// Assert
			require.NoError(t, err)
			matched, err := path.Match(pattern, got)
			require.NoError(t, err)
			assert.True(t, matched, "%q does not match %q", got, pattern)
			assert.Len(t, got, tt.wantLen)
		})
	}
}

func TestBranchMatchingIsRandom(t *testing.T) {
	// Arrange
	pattern := "release/*"

	// Act
	a, errA := BranchMatching(pattern)
	b, errB := BranchMatching(pattern)

	// Assert
	require.NoError(t, errA)
	require.NoError(t, errB)
	assert.NotEqual(t, a, b)
}

func TestBranchMatchingRejectsAPattern(t *testing.T) {
	tests := []struct {
		pattern string
		wantErr error
	}{
		{"release/[0-9]*", ErrUnsupportedPattern},
		{`release/\*`, ErrUnsupportedPattern},
		{"", ErrInvalidBranch},
		{"release/*/", ErrInvalidBranch},
		{"/release/*", ErrInvalidBranch},
		{"release..*", ErrInvalidBranch},
		{"release//*", ErrInvalidBranch},
		{"release/*.lock", ErrInvalidBranch},
		{"release/.*", ErrInvalidBranch},
		{"my release/*", ErrInvalidBranch},
		{"release:*", ErrInvalidBranch},
		{"release@{*", ErrInvalidBranch},
	}
	for _, tt := range tests {
		t.Run(tt.pattern, func(t *testing.T) {
			// Arrange
			pattern := tt.pattern

			// Act
			_, err := BranchMatching(pattern)

			// Assert
			require.ErrorIs(t, err, tt.wantErr)
		})
	}
}
