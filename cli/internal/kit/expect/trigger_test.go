package expect

import (
	"context"
	"errors"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"

	"github.com/delfimarime/hecate/cli/internal/kit/table"
	"github.com/delfimarime/hecate/cli/internal/workflow"
	"github.com/delfimarime/hecate/plugin-sdk/notation"
)

var errApprovals = errors.New("acme: approvals take no variables")

// newTriggerSource returns a Trigger source whose workflow exists, with jobs matched
// by member, read as the next poll each time, then the last one again.
func newTriggerSource(polls ...[]Job) *MockBasedTriggerSource {
	src := &MockBasedTriggerSource{}
	src.On("Require").Return(nil).Maybe()
	src.On("Match", mock.Anything, mock.Anything).Return(member).Maybe()
	n := 0
	src.On("Jobs", mock.Anything, false).Return(func() []Job {
		p := polls[min(n, len(polls)-1)]
		n++
		return p
	}, nil).Maybe()
	return src
}

func TestExpectationsUserTriggersJob(t *testing.T) {
	waiting := []Job{
		{ID: 1, Name: "deploy: [linux]", Status: workflow.StatusWaiting},
		{ID: 2, Name: "deploy: [macos]", Status: workflow.StatusWaiting},
	}
	tests := []struct {
		name       string
		polls      [][]Job
		variables  notation.Table
		wantParams []workflow.Variable
		trigger    error
		wantErr    error
	}{
		{name: "every member, once all wait", polls: [][]Job{nil, {{ID: 1, Name: "deploy: [linux]", Status: workflow.StatusPending}}, waiting}},
		{
			name:       "with variables",
			polls:      [][]Job{waiting},
			variables:  gherkinTable([]string{"name", "value"}, []string{"TARGET", "staging"}),
			wantParams: []workflow.Variable{{Name: "TARGET", Value: "staging"}},
		},
		{name: "the trigger fails", polls: [][]Job{waiting}, trigger: errNoProject, wantErr: errNoProject},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			inBubble(t, func(t *testing.T, ctx context.Context) {
				// Arrange
				src := newTriggerSource(tt.polls...)
				src.On("Trigger", mock.Anything, waiting, tt.wantParams).Return(tt.trigger).Once()
				x := New("acme", src)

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
	variables := gherkinTable([]string{"name", "value"}, []string{"TARGET", "staging"})
	tests := []struct {
		name      string
		src       Source
		opts      []Option
		variables notation.Table
		wantErr   error
	}{
		{name: "a source that cannot trigger", src: newSource(), wantErr: errNoTrigger},
		{name: "variables the provider takes none of", src: newTriggerSource(nil), opts: []Option{WithoutTriggerVariables(errApprovals)}, variables: variables, wantErr: errApprovals},
		{name: "a bad table", src: newTriggerSource(nil), variables: gherkinTable([]string{"key", "value"}), wantErr: table.ErrInvalid},
		{name: "the job finishes first", src: newTriggerSource([]Job{{Name: "deploy", Status: workflow.StatusSucceeded}}), wantErr: workflow.ErrUnexpectedStatus},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			inBubble(t, func(t *testing.T, ctx context.Context) {
				// Arrange
				// No Trigger expectation: none of them may trigger.
				x := New("acme", tt.src, tt.opts...)

				// Act
				_, err := x.UserTriggersJob(ctx, "deploy", tt.variables)

				// Assert
				require.ErrorIs(t, err, tt.wantErr)
				assert.ErrorContains(t, err, "acme: ")
			})
		})
	}
}
