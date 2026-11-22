package expect

import (
	"context"
	"errors"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"

	"github.com/delfimarime/hecate/cli/internal/integration/provider"
	"github.com/delfimarime/hecate/plugin-sdk/pkg/watch"
)

func TestExpectationsAwaitArtifacts(t *testing.T) {
	errList := errors.New("acme: cannot list")
	tests := []struct {
		name    string
		run     Run
		have    []string
		listErr error
		wantErr error
	}{
		{name: "every artifact", run: Run{Status: provider.StatusSucceeded}, have: []string{"report", "sbom"}},
		{name: "a missing artifact", run: Run{Status: provider.StatusFailed}, have: []string{"report"}, wantErr: ErrNotMet},
		{name: "the workflow never finishes", run: Run{Status: provider.StatusRunning}, wantErr: watch.ErrExpired},
		{name: "the workflow waits for a user", run: Run{Status: provider.StatusWaiting}, wantErr: provider.ErrUnexpectedStatus},
		{name: "a status with no equivalent", run: Run{StatusErr: errNoEquivalent}, wantErr: errNoEquivalent},
		{name: "the list fails", run: Run{Status: provider.StatusSucceeded}, listErr: errList, wantErr: errList},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			inBubble(t, func(t *testing.T, ctx context.Context) {
				// Arrange
				src := newSource()
				src.On("Run", mock.Anything, testRun).Return(tt.run, nil)
				x := newExpectations(src)
				list := func(_ context.Context, run int64) ([]string, error) {
					assert.Equal(t, testRun, run)
					return tt.have, tt.listErr
				}

				// Act
				err := x.AwaitArtifacts(ctx, []string{"report", "sbom"}, list)

				// Assert
				require.ErrorIs(t, err, tt.wantErr)
			})
		})
	}
}

func TestExpectationsAwaitArtifactsRequiresTheWorkflow(t *testing.T) {
	// Arrange
	x := New[int64]("acme", noProject(), &MockBasedSource{})

	// Act
	err := x.AwaitArtifacts(t.Context(), []string{"report"}, nil)

	// Assert
	require.ErrorIs(t, err, errNoProject)
}
