package runs

import (
	"errors"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/delfimarime/hecate/cli/pkg/sdk/workflow"
)

var errNotCreated = errors.New("acme: the branch is not created yet")

func TestTrackerStartBranch(t *testing.T) {
	tests := []struct {
		name          string
		ref           *workflow.GitRef
		defaultBranch string
		pending       error
		want          string
		wantErr       error
	}{
		{name: "the recorded branch", ref: &workflow.GitRef{Branch: "develop"}, defaultBranch: "main", want: "develop"},
		{name: "the default branch", defaultBranch: "main", want: "main"},
		{name: "a new branch not created yet", defaultBranch: "main", pending: errNotCreated, wantErr: errNotCreated},
		{name: "no default branch", wantErr: ErrNoBranch},
		{name: "no default branch, a new branch not created yet", pending: errNotCreated, wantErr: errNotCreated},
		{name: "the recorded branch, with no default", ref: &workflow.GitRef{Branch: "develop"}, want: "develop"},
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
		ref     *workflow.GitRef
		wantErr error
	}{
		{name: "the pushed commit", ref: &pushed},
		{name: "a branch with no commit", ref: &workflow.GitRef{Branch: "develop"}, wantErr: ErrNoCommit},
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

func TestTrackerStartReadsABrokenState(t *testing.T) {
	// Arrange
	r := New[int64, workflow.GitRef](&MockBasedFinder{}, brokenState{}, Config{Prefix: "acme"})

	// Act
	_, errBranch := r.StartBranch(&MockBasedPending{}, "main")
	_, errCommit := r.StartCommit()

	// Assert
	require.ErrorContains(t, errBranch, "acme: read the Git ref")
	require.ErrorContains(t, errCommit, "acme: read the Git ref")
}

func TestTrackerStartBranchWithoutARepository(t *testing.T) {
	// Arrange
	r, _ := newTracker(t)

	// Act
	_, err := r.StartBranch(nil, "")

	// Assert
	require.ErrorIs(t, err, ErrNoBranch)
}
