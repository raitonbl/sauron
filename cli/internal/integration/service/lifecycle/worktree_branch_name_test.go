package lifecycle

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestBranchName(t *testing.T) {
	tests := []struct {
		glob    string
		wantLen int
	}{
		{"release/*", len("release/") + suffixLength},
		{"sauron/*/fix", len("sauron//fix") + suffixLength},
		{"v?.?", len("v1.2")},
		{"feature-*-*", len("feature--") + 2*suffixLength},
		{"develop", len("develop")},
	}
	for _, tt := range tests {
		t.Run(tt.glob, func(t *testing.T) {
			// Arrange
			g := mustGlob(t, tt.glob)

			// Act
			got, err := (&Worktree{}).branchName(g)

			// Assert
			require.NoError(t, err)
			assert.True(t, g.Match(got), "%q does not match %q", got, tt.glob)
			assert.Len(t, got, tt.wantLen)
		})
	}
}

func TestBranchNameIsRandom(t *testing.T) {
	// Arrange
	g := mustGlob(t, "release/*")

	// Act
	a, errA := (&Worktree{}).branchName(g)
	b, errB := (&Worktree{}).branchName(g)

	// Assert
	require.NoError(t, errA)
	require.NoError(t, errB)
	assert.NotEqual(t, a, b)
}

func TestBranchNameRejectsAGlob(t *testing.T) {
	tests := []struct {
		glob    string
		wantMsg string
	}{
		{"", "is empty"},
		{"release/*/", "starts or ends with /"},
		{"/release/*", "starts or ends with /"},
		{"release..*", "contains .., // or @{"},
		{"release//*", "contains .., // or @{"},
		{"release/*.lock", "ends with . or .lock"},
		{"release/.*", "has a component that starts with a dot"},
		{"my release/*", "contains a space"},
		{"release:*", "contains a space"},
		{"release@{*", "contains .., // or @{"},
	}
	for _, tt := range tests {
		t.Run(tt.glob, func(t *testing.T) {
			// Arrange
			g := mustGlob(t, tt.glob)

			// Act
			_, err := (&Worktree{}).branchName(g)

			// Assert
			require.ErrorIs(t, err, errInvalidBranch)
			assert.ErrorContains(t, err, tt.wantMsg)
		})
	}
}
