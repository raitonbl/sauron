package github

import (
	"testing"

	"github.com/stretchr/testify/assert"
)

func TestResourceRemovable(t *testing.T) {
	tests := []struct {
		kind Kind
		want bool
	}{
		{KindCommit, false},
		{KindBranch, true},
		{KindWorkflowRun, true},
		{KindPullRequest, true},
	}
	for _, tt := range tests {
		t.Run(string(tt.kind), func(t *testing.T) {
			// Arrange
			r := Resource{Kind: tt.kind}

			// Act
			got := r.Removable()

			// Assert
			assert.Equal(t, tt.want, got)
		})
	}
}
