package expect

import (
	"context"
	"errors"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"

	"github.com/delfimarime/sauron/cli/internal/integration/service"
)

var errApprovals = errors.New("acme: approvals take no variables")

// newTriggerSource returns a JobTrigger source with jobs matched by member, read as
// the next poll each time, then the last one again.
func newTriggerSource(t *testing.T, polls ...[]Job) *MockBasedTriggerSource {
	src := &MockBasedTriggerSource{}
	src.Test(t)
	t.Cleanup(func() { src.AssertExpectations(t) })
	src.On("Match", mock.Anything, mock.Anything).Return(member).Maybe()
	src.On("Jobs", mock.Anything, testRun, false).Return(sequence(polls...), nil).Maybe()
	return src
}

func TestExpectationsUserTriggersJob(t *testing.T) {
	waiting := []Job{
		{ID: 1, Name: "deploy: [linux]", Status: service.StatusWaiting},
		{ID: 2, Name: "deploy: [macos]", Status: service.StatusWaiting},
	}
	tests := []struct {
		name      string
		polls     [][]Job
		variables []service.Variable
		trigger   error
		wantErr   error
		wantMsg   string
	}{
		{name: "every member, once all wait", polls: [][]Job{nil, {{ID: 1, Name: "deploy: [linux]", Status: service.StatusPending}}, waiting}},
		{
			name:      "with variables",
			polls:     [][]Job{waiting},
			variables: []service.Variable{{Name: "TARGET", Value: "staging"}},
		},
		{name: "the trigger fails", polls: [][]Job{waiting}, trigger: errNoProject, wantErr: errNoProject, wantMsg: "acme: no project"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			inBubble(t, func(t *testing.T, ctx context.Context) {
				// Arrange
				src := newTriggerSource(t, tt.polls...)
				src.On("Trigger", mock.Anything, testRun, waiting, tt.variables).Return(tt.trigger).Once()
				x := newExpectations(t, src)

				// Act
				got, err := x.UserTriggersJob(ctx, "deploy", tt.variables)

				// Assert
				assert.Equal(t, ctx, got)
				require.ErrorIs(t, err, tt.wantErr)
				if tt.wantErr != nil {
					assert.EqualError(t, err, tt.wantMsg)
				}
			})
		})
	}
}

func TestExpectationsUserTriggersJobRejections(t *testing.T) {
	variables := []service.Variable{{Name: "TARGET", Value: "staging"}}
	tests := []struct {
		name      string
		src       func(*testing.T) Source[int64]
		opts      []Option
		variables []service.Variable
		wantErr   error
		wantMsg   string
	}{
		{name: "a source that cannot trigger", src: func(t *testing.T) Source[int64] { return newSource(t) }, wantErr: errNoTrigger, wantMsg: "acme: triggering a job is not supported"},
		{name: "variables the provider takes none of", src: func(t *testing.T) Source[int64] { return newTriggerSource(t, nil) }, opts: []Option{WithoutTriggerVariables(errApprovals)}, variables: variables, wantErr: errApprovals, wantMsg: "acme: approvals take no variables"},
		{name: "the job finishes first", src: func(t *testing.T) Source[int64] {
			return newTriggerSource(t, []Job{{Name: "deploy", Status: service.StatusSucceeded}})
		}, wantErr: service.ErrUnexpectedStatus, wantMsg: "acme: job deploy: service: unexpected status: ended SUCCEEDED, expected WAITING"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			inBubble(t, func(t *testing.T, ctx context.Context) {
				// Arrange
				// No Trigger expectation: none of them may trigger.
				x := newExpectations(t, tt.src(t), tt.opts...)

				// Act
				_, err := x.UserTriggersJob(ctx, "deploy", tt.variables)

				// Assert
				require.ErrorIs(t, err, tt.wantErr)
				assert.EqualError(t, err, tt.wantMsg)
			})
		})
	}
}
