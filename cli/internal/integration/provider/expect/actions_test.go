package expect

import (
	"context"
	"errors"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"

	"github.com/delfimarime/hecate/cli/internal/integration/provider"
)

var errApprovals = errors.New("acme: approvals take no variables")

// newTriggerSource returns a JobTrigger source with jobs matched by member, read as
// the next poll each time, then the last one again.
func newTriggerSource(polls ...[]Job) *MockBasedTriggerSource {
	src := &MockBasedTriggerSource{}
	src.On("Match", mock.Anything, mock.Anything).Return(member).Maybe()
	n := 0
	src.On("Jobs", mock.Anything, testRun, false).Return(func() []Job {
		p := polls[min(n, len(polls)-1)]
		n++
		return p
	}, nil).Maybe()
	return src
}

func TestExpectationsUserTriggersJob(t *testing.T) {
	waiting := []Job{
		{ID: 1, Name: "deploy: [linux]", Status: provider.StatusWaiting},
		{ID: 2, Name: "deploy: [macos]", Status: provider.StatusWaiting},
	}
	tests := []struct {
		name      string
		polls     [][]Job
		variables []provider.Variable
		trigger   error
		wantErr   error
	}{
		{name: "every member, once all wait", polls: [][]Job{nil, {{ID: 1, Name: "deploy: [linux]", Status: provider.StatusPending}}, waiting}},
		{
			name:      "with variables",
			polls:     [][]Job{waiting},
			variables: []provider.Variable{{Name: "TARGET", Value: "staging"}},
		},
		{name: "the trigger fails", polls: [][]Job{waiting}, trigger: errNoProject, wantErr: errNoProject},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			inBubble(t, func(t *testing.T, ctx context.Context) {
				// Arrange
				src := newTriggerSource(tt.polls...)
				src.On("Trigger", mock.Anything, testRun, waiting, tt.variables).Return(tt.trigger).Once()
				x := newExpectations(src)

				// Act
				got, err := x.UserTriggersJob(ctx, "deploy", tt.variables)

				// Assert
				assert.Equal(t, ctx, got)
				require.ErrorIs(t, err, tt.wantErr)
				src.AssertExpectations(t)
			})
		})
	}
}

func TestExpectationsUserTriggersJobRejections(t *testing.T) {
	variables := []provider.Variable{{Name: "TARGET", Value: "staging"}}
	tests := []struct {
		name      string
		src       Source[int64]
		opts      []Option
		variables []provider.Variable
		wantErr   error
	}{
		{name: "a source that cannot trigger", src: newSource(), wantErr: errNoTrigger},
		{name: "variables the provider takes none of", src: newTriggerSource(nil), opts: []Option{WithoutTriggerVariables(errApprovals)}, variables: variables, wantErr: errApprovals},
		{name: "the job finishes first", src: newTriggerSource([]Job{{Name: "deploy", Status: provider.StatusSucceeded}}), wantErr: provider.ErrUnexpectedStatus},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			inBubble(t, func(t *testing.T, ctx context.Context) {
				// Arrange
				// No Trigger expectation: none of them may trigger.
				x := newExpectations(tt.src, tt.opts...)

				// Act
				_, err := x.UserTriggersJob(ctx, "deploy", tt.variables)

				// Assert
				require.ErrorIs(t, err, tt.wantErr)
				assert.ErrorContains(t, err, "acme: ")
			})
		})
	}
}
