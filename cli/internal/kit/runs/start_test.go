package runs

import (
	"errors"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/delfimarime/hecate/plugin-sdk/scenario"
)

var errNotCreated = errors.New("acme: the branch is not created yet")

func TestTrackerStartBranch(t *testing.T) {
	tests := []struct {
		name          string
		ref           *scenario.GitRef
		defaultBranch string
		pending       error
		want          string
		wantErr       error
	}{
		{name: "the recorded branch", ref: &scenario.GitRef{Branch: "develop"}, defaultBranch: "main", want: "develop"},
		{name: "the default branch", defaultBranch: "main", want: "main"},
		{name: "a new branch not created yet", defaultBranch: "main", pending: errNotCreated, wantErr: errNotCreated},
		{name: "no default branch", wantErr: ErrNoBranch},
		{name: "no default branch, a new branch not created yet", pending: errNotCreated, wantErr: errNotCreated},
		{name: "the recorded branch, with no default", ref: &scenario.GitRef{Branch: "develop"}, want: "develop"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Arrange
			r, _ := newTracker(t)
			if tt.ref != nil {
				record(t, r, *tt.ref)
			}
			tree := &MockBasedPending{}
			tree.On("RequireBranchCreated").Return(tt.pending).Maybe()

			// Act
			got, err := r.StartBranch(tree, tt.defaultBranch)

			// Assert
			require.ErrorIs(t, err, tt.wantErr)
			assert.Equal(t, tt.want, got)
		})
	}
}

func TestTrackerStartCommit(t *testing.T) {
	tests := []struct {
		name    string
		ref     *scenario.GitRef
		wantErr error
	}{
		{name: "the pushed commit", ref: &pushed},
		{name: "a branch with no commit", ref: &scenario.GitRef{Branch: "develop"}, wantErr: ErrNoCommit},
		{name: "nothing recorded", wantErr: ErrNoCommit},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Arrange
			r, _ := newTracker(t)
			if tt.ref != nil {
				record(t, r, *tt.ref)
			}

			// Act
			got, err := r.StartCommit()

			// Assert
			require.ErrorIs(t, err, tt.wantErr)
			if tt.wantErr == nil {
				assert.Equal(t, pushed, got)
			} else {
				assert.ErrorContains(t, err, "acme: ")
			}
		})
	}
}

func TestTrackerCheckHead(t *testing.T) {
	tests := []struct {
		name    string
		got     string
		wantErr error
	}{
		{name: "the commit", got: "4f2a9c1"},
		{name: "the branch moved on", got: "a1b2c3d", wantErr: ErrCommitNotHead},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Arrange
			r, _ := newTracker(t)

			// Act
			err := r.CheckHead(testRun, tt.got, "4f2a9c1")

			// Assert
			require.ErrorIs(t, err, tt.wantErr)
		})
	}
}

func TestTrackerStartBranchWithoutARepository(t *testing.T) {
	// Arrange
	r, _ := newTracker(t)

	// Act
	_, err := r.StartBranch(nil, "")

	// Assert
	require.ErrorIs(t, err, ErrNoBranch)
}
