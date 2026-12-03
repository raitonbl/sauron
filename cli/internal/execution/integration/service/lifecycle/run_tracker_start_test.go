package lifecycle

import (
	"errors"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/raitonbl/sauron/plugin-sdk/step"
)

var errNotCreated = errors.New("acme: the branch is not created yet")

func TestRunTrackerStartBranch(t *testing.T) {
	tests := []struct {
		name          string
		ref           *step.GitRef
		defaultBranch string
		pending       error
		want          string
		wantErr       error
	}{
		{name: "the recorded branch", ref: &step.GitRef{Branch: "develop"}, defaultBranch: "main", want: "develop"},
		{name: "the default branch", defaultBranch: "main", want: "main"},
		{name: "a new branch not created yet", defaultBranch: "main", pending: errNotCreated, wantErr: errNotCreated},
		{name: "no default branch", wantErr: ErrNoStartBranch},
		{name: "no default branch, a new branch not created yet", pending: errNotCreated, wantErr: errNotCreated},
		{name: "the recorded branch, with no default", ref: &step.GitRef{Branch: "develop"}, want: "develop"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Arrange
			fx := newRunTracker(t)
			r, s := fx.runs, fx.state
			if tt.ref != nil {
				recordGitRef(s, *tt.ref)
			}
			tree := &MockBasedPendingBranch{}
			tree.On("RequireBranchCreated").Return(tt.pending).Maybe()

			// Act
			got, err := r.StartBranch(tree, tt.defaultBranch)

			// Assert
			require.ErrorIs(t, err, tt.wantErr)
			assert.Equal(t, tt.want, got)
		})
	}
}

func TestRunTrackerStartCommit(t *testing.T) {
	tests := []struct {
		name    string
		ref     *step.GitRef
		wantErr error
	}{
		{name: "the pushed commit", ref: &pushedRef},
		{name: "a branch with no commit", ref: &step.GitRef{Branch: "develop"}, wantErr: ErrNoCommit},
		{name: "nothing recorded", wantErr: ErrNoCommit},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Arrange
			fx := newRunTracker(t)
			r, s := fx.runs, fx.state
			if tt.ref != nil {
				recordGitRef(s, *tt.ref)
			}

			// Act
			got, err := r.StartCommit()

			// Assert
			require.ErrorIs(t, err, tt.wantErr)
			if tt.wantErr == nil {
				assert.Equal(t, pushedRef, got)
			} else {
				assert.ErrorContains(t, err, "acme: ")
			}
		})
	}
}

func TestRunTrackerCheckHead(t *testing.T) {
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
			r := newRunTracker(t).runs

			// Act
			err := r.CheckHead(testRun, tt.got, "4f2a9c1")

			// Assert
			require.ErrorIs(t, err, tt.wantErr)
		})
	}
}

func TestRunTrackerStartBranchWithoutARepository(t *testing.T) {
	// Arrange
	r := newRunTracker(t).runs

	// Act
	_, err := r.StartBranch(nil, "")

	// Assert
	require.ErrorIs(t, err, ErrNoStartBranch)
}
