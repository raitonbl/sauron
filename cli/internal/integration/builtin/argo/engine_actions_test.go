package argo

import (
	"context"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"

	"github.com/delfimarime/hecate/cli/internal/integration/provider"
	"github.com/delfimarime/hecate/cli/internal/integration/provider/runs"
	"github.com/delfimarime/hecate/cli/internal/integration/provider/undo"
	"github.com/delfimarime/hecate/plugin-sdk/pkg/watch"
	"github.com/delfimarime/hecate/plugin-sdk/step"
)

var templates = []string{"ci", "release-main", "release-hotfix"}

func TestEngineWorkflowIsStarted(t *testing.T) {
	pushed := step.GitRef{Branch: "develop", SHA: "4f2a9c1", Event: step.EventPush}
	tests := []struct {
		name      string
		onCommit  bool
		using     string
		variables []provider.Variable
		want      []string
	}{
		{name: "on the branch", using: "ci", want: []string{"git-ref=develop"}},
		{name: "on the commit", using: "ci", onCommit: true, want: []string{"git-ref=4f2a9c1"}},
		{
			name:      "with variables, in the table's order",
			using:     "c*",
			variables: []provider.Variable{{Name: "TARGET", Value: "staging"}, {Name: "DRY_RUN", Value: "true"}},
			want:      []string{"git-ref=develop", "TARGET=staging", "DRY_RUN=true"},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Arrange
			s := openState(t)
			e, c := newEngineOn(t, s)
			using(t, e, tt.using)
			require.NoError(t, s.WithGitRef(pushed))
			c.On("Templates", mock.Anything).Return(templates, nil)
			c.On("Submit", mock.Anything, "ci", tt.want).Return(wf(""), nil)
			start := e.WorkflowIsStartedOnBranch
			if tt.onCommit {
				start = e.WorkflowIsStartedOnCommit
			}
			ctx := t.Context()

			// Act
			got, err := start(ctx, tt.variables)

			// Assert
			require.NoError(t, err)
			assert.Equal(t, ctx, got)
			name, known := e.Known()
			assert.True(t, known)
			assert.Equal(t, testWorkflow, name)
			c.On("Workflow", mock.Anything, testWorkflow).Return(wf("Running"), nil)
			c.On("Stop", mock.Anything, testWorkflow).Return(nil)
			require.NoError(t, e.Cleanup(ctx, undo.Options{}), "cleanup stops the submitted workflow")
		})
	}
}

func TestEngineWorkflowIsStartedRejections(t *testing.T) {
	tests := []struct {
		name      string
		onCommit  bool
		ref       step.GitRef
		using     string
		variables []provider.Variable
		setup     func(*MockBasedClient)
		wantErr   error
	}{
		{name: "no branch", wantErr: runs.ErrNoStartBranch},
		{name: "no commit", onCommit: true, ref: step.GitRef{Branch: "develop"}, wantErr: runs.ErrNoCommit},
		{
			name:      "the parameters set the refParameter",
			ref:       step.GitRef{Branch: "develop"},
			variables: []provider.Variable{{Name: testRef, Value: "main"}},
			wantErr:   ErrRefParameter,
		},
		{
			name:    "more than one template",
			ref:     step.GitRef{Branch: "develop"},
			setup:   func(c *MockBasedClient) { c.On("Templates", mock.Anything).Return(templates, nil) },
			wantErr: runs.ErrAmbiguousWorkflow,
		},
		{
			name:    "no template",
			ref:     step.GitRef{Branch: "develop"},
			using:   "deploy",
			setup:   func(c *MockBasedClient) { c.On("Templates", mock.Anything).Return(templates, nil) },
			wantErr: runs.ErrNoWorkflowMatches,
		},
		{
			name:    "the templates cannot be listed",
			ref:     step.GitRef{Branch: "develop"},
			setup:   func(c *MockBasedClient) { c.On("Templates", mock.Anything).Return(nil, errArgo) },
			wantErr: errArgo,
		},
		{
			name:  "the submission fails",
			ref:   step.GitRef{Branch: "develop"},
			using: "ci",
			setup: func(c *MockBasedClient) {
				c.On("Templates", mock.Anything).Return(templates, nil)
				c.On("Submit", mock.Anything, "ci", mock.Anything).Return(nil, errArgo)
			},
			wantErr: errArgo,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Arrange
			s := openState(t)
			e, c := newEngineOn(t, s)
			using(t, e, tt.using)
			require.NoError(t, s.WithGitRef(tt.ref))
			if tt.setup != nil {
				tt.setup(c)
			}
			start := e.WorkflowIsStartedOnBranch
			if tt.onCommit {
				start = e.WorkflowIsStartedOnCommit
			}

			// Act
			_, err := start(t.Context(), tt.variables)

			// Assert
			require.ErrorIs(t, err, tt.wantErr)
			_, known := e.Known()
			assert.False(t, known)
			require.NoError(t, e.Cleanup(t.Context(), undo.Options{}), "nothing to undo")
		})
	}
}

func TestEngineUserTriggersJob(t *testing.T) {
	approve := Node{ID: "a", DisplayName: "approve", Type: nodeSuspend, Phase: "Running"}
	tests := []struct {
		name      string
		variables []provider.Variable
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
			variables: []provider.Variable{{Name: "approver", Value: "qa"}},
			node:      approve,
			setup: func(c *MockBasedClient) {
				set := c.On("SetOutputs", mock.Anything, testWorkflow, "a", map[string]string{"approver": "qa"}).Return(nil)
				c.On("Resume", mock.Anything, testWorkflow, "a").Return(nil).NotBefore(set)
			},
		},
		{name: "the step never waits", node: pod("a", "approve", "Running"), wantErr: watch.ErrExpired},
		{
			name:      "the variables cannot be set",
			variables: []provider.Variable{{Name: "approver", Value: "qa"}},
			node:      approve,
			setup: func(c *MockBasedClient) {
				c.On("SetOutputs", mock.Anything, testWorkflow, "a", mock.Anything).Return(errArgo)
			},
			wantErr: errArgo,
		},
		{
			name:    "the step cannot be resumed",
			node:    approve,
			setup:   func(c *MockBasedClient) { c.On("Resume", mock.Anything, testWorkflow, "a").Return(errArgo) },
			wantErr: errArgo,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			inBubble(t, func(t *testing.T, ctx context.Context) {
				// Arrange
				e, c := newWorkflowEngine(t)
				c.On("Workflow", mock.Anything, testWorkflow).Return(wf("Running", tt.node), nil)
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
