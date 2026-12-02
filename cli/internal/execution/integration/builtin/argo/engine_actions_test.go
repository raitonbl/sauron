package argo

import (
	"context"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"

	"github.com/raitonbl/sauron/plugin-sdk/pkg/watch"
	"github.com/raitonbl/sauron/plugin-sdk/step"

	"github.com/raitonbl/sauron/cli/internal/execution/integration/service"
	"github.com/raitonbl/sauron/cli/internal/execution/integration/service/lifecycle"
)

var templates = []string{"ci", "release-main", "release-hotfix"}

func TestEngineWorkflowIsStarted(t *testing.T) {
	pushed := step.GitRef{Branch: "develop", SHA: "4f2a9c1", Event: step.EventPush}
	tests := []struct {
		name      string
		sentence  func(*Engine, context.Context, []service.Variable) (context.Context, error)
		using     string
		variables []service.Variable
		want      []string
	}{
		{name: "on the branch", sentence: (*Engine).WorkflowIsStartedOnBranch, using: "ci", want: []string{"git-ref=develop"}},
		{name: "on the commit", sentence: (*Engine).WorkflowIsStartedOnCommit, using: "ci", want: []string{"git-ref=4f2a9c1"}},
		{
			name:      "with variables, in the table's order",
			sentence:  (*Engine).WorkflowIsStartedOnBranch,
			using:     "c*",
			variables: []service.Variable{{Name: "TARGET", Value: "staging"}, {Name: "DRY_RUN", Value: "true"}},
			want:      []string{"git-ref=develop", "TARGET=staging", "DRY_RUN=true"},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Arrange
			s := openState(t)
			e, c := newEngineOn(t, s)
			useWorkflow(t, e, tt.using)
			require.NoError(t, s.SetGitRef(pushed))
			c.On("Templates", mock.Anything).Return(templates, nil)
			c.On("Submit", mock.Anything, "ci", tt.want).Return(testWorkflowIn(""), nil)
			ctx := t.Context()

			// Act
			got, err := tt.sentence(e, ctx, tt.variables)

			// Assert
			require.NoError(t, err)
			assert.Equal(t, ctx, got)
			name, known := e.KnownRun()
			assert.True(t, known)
			assert.Equal(t, testWorkflow, name)
		})
	}
}

func TestEngineWorkflowIsStartedRejections(t *testing.T) {
	tests := []struct {
		name      string
		sentence  func(*Engine, context.Context, []service.Variable) (context.Context, error)
		ref       step.GitRef
		using     string
		variables []service.Variable
		setup     func(*MockBasedClient)
		wantErr   error
	}{
		{name: "no branch", sentence: (*Engine).WorkflowIsStartedOnBranch, wantErr: lifecycle.ErrNoStartBranch},
		{name: "no commit", sentence: (*Engine).WorkflowIsStartedOnCommit, ref: step.GitRef{Branch: "develop"}, wantErr: lifecycle.ErrNoCommit},
		{
			name:      "the parameters set the refParameter",
			sentence:  (*Engine).WorkflowIsStartedOnBranch,
			ref:       step.GitRef{Branch: "develop"},
			variables: []service.Variable{{Name: testRef, Value: "main"}},
			wantErr:   errRefParameter,
		},
		{
			name:     "more than one template",
			sentence: (*Engine).WorkflowIsStartedOnBranch,
			ref:      step.GitRef{Branch: "develop"},
			setup:    func(c *MockBasedClient) { c.On("Templates", mock.Anything).Return(templates, nil) },
			wantErr:  lifecycle.ErrAmbiguousWorkflow,
		},
		{
			name:     "no template",
			sentence: (*Engine).WorkflowIsStartedOnBranch,
			ref:      step.GitRef{Branch: "develop"},
			using:    "deploy",
			setup:    func(c *MockBasedClient) { c.On("Templates", mock.Anything).Return(templates, nil) },
			wantErr:  lifecycle.ErrNoWorkflowMatches,
		},
		{
			name:     "the templates cannot be listed",
			sentence: (*Engine).WorkflowIsStartedOnBranch,
			ref:      step.GitRef{Branch: "develop"},
			setup:    func(c *MockBasedClient) { c.On("Templates", mock.Anything).Return(nil, errBoom) },
			wantErr:  errBoom,
		},
		{
			name:     "the submission fails",
			sentence: (*Engine).WorkflowIsStartedOnBranch,
			ref:      step.GitRef{Branch: "develop"},
			using:    "ci",
			setup: func(c *MockBasedClient) {
				c.On("Templates", mock.Anything).Return(templates, nil)
				c.On("Submit", mock.Anything, "ci", mock.Anything).Return(nil, errBoom)
			},
			wantErr: errBoom,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Arrange
			s := openState(t)
			e, c := newEngineOn(t, s)
			useWorkflow(t, e, tt.using)
			require.NoError(t, s.SetGitRef(tt.ref))
			if tt.setup != nil {
				tt.setup(c)
			}

			// Act
			_, err := tt.sentence(e, t.Context(), tt.variables)

			// Assert
			require.ErrorIs(t, err, tt.wantErr)
			_, known := e.KnownRun()
			assert.False(t, known)
			require.NoError(t, e.Cleanup(t.Context(), lifecycle.UndoOptions{}), "nothing to undo")
		})
	}
}

func TestEngineUserTriggersJob(t *testing.T) {
	approve := Node{ID: "a", DisplayName: "approve", Type: nodeSuspend, Phase: "Running"}
	tests := []struct {
		name      string
		variables []service.Variable
		node      Node
		setup     func(*MockBasedClient)
		wantErr   error
	}{
		{
			name:  "resumes the waiting step",
			node:  approve,
			setup: func(c *MockBasedClient) { c.On("Resume", mock.Anything, testWorkflow, "a").Return(nil) },
		},
		{
			name:      "supplies the variables first",
			variables: []service.Variable{{Name: "approver", Value: "qa"}},
			node:      approve,
			setup: func(c *MockBasedClient) {
				set := c.On("SetOutputs", mock.Anything, testWorkflow, "a", map[string]string{"approver": "qa"}).Return(nil)
				c.On("Resume", mock.Anything, testWorkflow, "a").Return(nil).NotBefore(set)
			},
		},
		{name: "the step never waits", node: pod("a", "approve", "Running"), wantErr: watch.ErrExpired},
		{
			name:      "the variables cannot be set",
			variables: []service.Variable{{Name: "approver", Value: "qa"}},
			node:      approve,
			setup: func(c *MockBasedClient) {
				c.On("SetOutputs", mock.Anything, testWorkflow, "a", mock.Anything).Return(errBoom)
			},
			wantErr: errBoom,
		},
		{
			name:    "the step cannot be resumed",
			node:    approve,
			setup:   func(c *MockBasedClient) { c.On("Resume", mock.Anything, testWorkflow, "a").Return(errBoom) },
			wantErr: errBoom,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			inBubble(t, func(t *testing.T, ctx context.Context) {
				// Arrange
				e, c := newWorkflowEngine(t)
				c.On("Workflow", mock.Anything, testWorkflow).Return(testWorkflowIn("Running", tt.node), nil)
				if tt.setup != nil {
					tt.setup(c)
				}

				// Act
				_, err := e.UserTriggersJob(ctx, "approve", tt.variables)

				// Assert
				require.ErrorIs(t, err, tt.wantErr)
			})
		})
	}
}
