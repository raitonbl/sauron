package expect

import (
	"context"
	"errors"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"

	"github.com/raitonbl/sauron/plugin-sdk/pkg/watch"

	"github.com/raitonbl/sauron/cli/internal/execution/integration/service"
)

func TestExpectationsAwaitWorkflowArtifacts(t *testing.T) {
	errList := errors.New("acme: cannot list")
	tests := []struct {
		name    string
		run     Run
		have    []string
		listErr error
		wantErr error
		wantMsg string
	}{
		{name: "every artifact", run: Run{Status: service.StatusSucceeded}, have: []string{"report", "sbom"}},
		{name: "a missing artifact", run: Run{Status: service.StatusFailed}, have: []string{"report"}, wantErr: ErrNotMet, wantMsg: `acme: expectation not met: the workflow has no artifact "sbom"`},
		{name: "the workflow never finishes", run: Run{Status: service.StatusRunning}, wantErr: watch.ErrExpired, wantMsg: "acme: watch: expired: context deadline exceeded: the workflow is RUNNING"},
		{name: "the workflow waits for a user", run: Run{Status: service.StatusWaiting}, wantErr: service.ErrUnexpectedStatus, wantMsg: "acme: workflow: unexpected status: WAITING, waiting for a user"},
		{name: "a status with no equivalent", run: Run{StatusErr: errNoEquivalent}, wantErr: errNoEquivalent, wantMsg: "acme: status has no equivalent"},
		{name: "the list fails", run: Run{Status: service.StatusSucceeded}, listErr: errList, wantErr: errList, wantMsg: "acme: cannot list"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			inBubble(t, func(t *testing.T, ctx context.Context) {
				// Arrange
				src := newSource(t)
				src.On("Run", mock.Anything, testRun).Return(tt.run, nil)
				x := newExpectations(t, src)
				list := func(_ context.Context, run int64) ([]string, error) {
					assert.Equal(t, testRun, run)
					return tt.have, tt.listErr
				}

				// Act
				err := x.AwaitWorkflowArtifacts(ctx, []string{"report", "sbom"}, list)

				// Assert
				require.ErrorIs(t, err, tt.wantErr)
				if tt.wantErr != nil {
					assert.EqualError(t, err, tt.wantMsg)
				}
			})
		})
	}
}

func TestExpectationsAwaitWorkflowArtifactsRequiresTheWorkflow(t *testing.T) {
	// Arrange
	x := New[int64]("acme", newLocatorWithoutProject(t), newSource(t), newFolder(t.TempDir()))

	// Act
	err := x.AwaitWorkflowArtifacts(t.Context(), []string{"report"}, nil)

	// Assert
	require.ErrorIs(t, err, errNoProject)
}
