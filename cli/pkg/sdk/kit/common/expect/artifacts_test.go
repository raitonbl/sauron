package expect

import (
	"context"
	"errors"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"

	"github.com/delfimarime/hecate/cli/pkg/sdk/kit/common/table"
	"github.com/delfimarime/hecate/cli/pkg/sdk/kit/common/watch"
	"github.com/delfimarime/hecate/cli/pkg/sdk/workflow"
)

func TestExpectationsArtifactNames(t *testing.T) {
	tests := []struct {
		name    string
		rows    [][]string
		want    []string
		wantErr error
	}{
		{name: "an artifact column", rows: [][]string{{"artifact"}, {"report"}, {"sbom"}}, want: []string{"report", "sbom"}},
		{name: "another column", rows: [][]string{{"name"}, {"report"}}, wantErr: table.ErrInvalid},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Arrange
			x := New("acme", newSource())

			// Act
			got, err := x.ArtifactNames(gherkinTable(tt.rows...))

			// Assert
			require.ErrorIs(t, err, tt.wantErr)
			assert.Equal(t, tt.want, got)
		})
	}
}

func TestExpectationsAwaitArtifacts(t *testing.T) {
	errList := errors.New("acme: cannot list")
	tests := []struct {
		name    string
		run     Run
		have    []string
		listErr error
		wantErr error
	}{
		{name: "every artifact", run: Run{Status: workflow.StatusSucceeded}, have: []string{"report", "sbom"}},
		{name: "a missing artifact", run: Run{Status: workflow.StatusFailed}, have: []string{"report"}, wantErr: ErrNotMet},
		{name: "the workflow never finishes", run: Run{Status: workflow.StatusRunning}, wantErr: watch.ErrExpired},
		{name: "the workflow waits for a user", run: Run{Status: workflow.StatusWaiting}, wantErr: workflow.ErrUnexpectedStatus},
		{name: "a status with no equivalent", run: Run{StatusErr: errNoEquivalent}, wantErr: errNoEquivalent},
		{name: "the list fails", run: Run{Status: workflow.StatusSucceeded}, listErr: errList, wantErr: errList},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			inBubble(t, func(t *testing.T, ctx context.Context) {
				// Arrange
				src := newSource()
				src.On("Run", mock.Anything).Return(tt.run, nil)
				x := New("acme", src)
				list := func(context.Context) ([]string, error) { return tt.have, tt.listErr }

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
	src := &MockBasedSource{}
	src.On("Require").Return(errNoProject)
	x := New("acme", src)

	// Act
	err := x.AwaitArtifacts(t.Context(), []string{"report"}, nil)

	// Assert
	require.ErrorIs(t, err, errNoProject)
}
