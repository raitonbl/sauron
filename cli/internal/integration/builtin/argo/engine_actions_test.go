package argo

import (
	"context"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"

	"github.com/delfimarime/hecate/cli/internal/kit/runs"
	"github.com/delfimarime/hecate/cli/internal/kit/table"
	"github.com/delfimarime/hecate/cli/internal/kit/watch"

	"github.com/delfimarime/hecate/plugin-sdk/notation"
	"github.com/delfimarime/hecate/plugin-sdk/scenario"
)

var templates = []string{"ci", "release-main", "release-hotfix"}

func TestEngineWorkflowIsStarted(t *testing.T) {
	pushed := scenario.GitRef{Branch: "develop", SHA: "4f2a9c1", Event: scenario.EventPush}
	tests := []struct {
		name      string
		onCommit  bool
		using     string
		variables notation.Table
		want      []string
	}{
		{name: "on the branch", using: "ci", want: []string{"git-ref=develop"}},
		{name: "on the commit", using: "ci", onCommit: true, want: []string{"git-ref=4f2a9c1"}},
		{
			name:      "with variables, in the table's order",
			using:     "c*",
			variables: gherkinTable([]string{"name", "value"}, []string{"TARGET", "staging"}, []string{"DRY_RUN", "true"}),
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
			require.NoError(t, e.Cleanup(ctx), "cleanup stops the submitted workflow")
		})
	}
}

func TestEngineWorkflowIsStartedRejections(t *testing.T) {
	tests := []struct {
		name      string
		onCommit  bool
		ref       scenario.GitRef
		using     string
		variables notation.Table
		setup     func(*MockBasedClient)
		wantErr   error
	}{
		{name: "no branch", wantErr: runs.ErrNoBranch},
		{name: "no commit", onCommit: true, ref: scenario.GitRef{Branch: "develop"}, wantErr: runs.ErrNoCommit},
		{name: "a bad table", ref: scenario.GitRef{Branch: "develop"}, variables: gherkinTable([]string{"key"}), wantErr: table.ErrInvalid},
		{
			name:      "the parameters set the refParameter",
			ref:       scenario.GitRef{Branch: "develop"},
			variables: gherkinTable([]string{"name", "value"}, []string{testRef, "main"}),
			wantErr:   ErrRefParameter,
		},
		{
			name:    "more than one template",
			ref:     scenario.GitRef{Branch: "develop"},
			setup:   func(c *MockBasedClient) { c.On("Templates", mock.Anything).Return(templates, nil) },
			wantErr: runs.ErrAmbiguousWorkflow,
		},
		{
			name:    "no template",
			ref:     scenario.GitRef{Branch: "develop"},
			using:   "deploy",
			setup:   func(c *MockBasedClient) { c.On("Templates", mock.Anything).Return(templates, nil) },
			wantErr: runs.ErrNoWorkflowMatches,
		},
		{
			name:    "the templates cannot be listed",
			ref:     scenario.GitRef{Branch: "develop"},
			setup:   func(c *MockBasedClient) { c.On("Templates", mock.Anything).Return(nil, errArgo) },
			wantErr: errArgo,
		},
		{
			name:  "the submission fails",
			ref:   scenario.GitRef{Branch: "develop"},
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
			require.NoError(t, e.Cleanup(t.Context()), "nothing to undo")
		})
	}
}

func TestEngineUserTriggersJob(t *testing.T) {
	approve := Node{ID: "a", DisplayName: "approve", Type: nodeSuspend, Phase: "Running"}
	tests := []struct {
		name      string
		variables notation.Table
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
			variables: gherkinTable([]string{"name", "value"}, []string{"approver", "qa"}),
			node:      approve,
			setup: func(c *MockBasedClient) {
				set := c.On("SetOutputs", mock.Anything, testWorkflow, "a", map[string]string{"approver": "qa"}).Return(nil)
				c.On("Resume", mock.Anything, testWorkflow, "a").Return(nil).NotBefore(set)
			},
		},
		{name: "the step never waits", node: pod("a", "approve", "Running"), wantErr: watch.ErrExpired},
		{
			name:      "the variables cannot be set",
			variables: gherkinTable([]string{"name", "value"}, []string{"approver", "qa"}),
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

func TestEngineUserTriggersJobRejectsABadTable(t *testing.T) {
	// Arrange
	e, _ := newWorkflowEngine(t)

	// Act
	_, err := e.UserTriggersJob(t.Context(), "approve", gherkinTable([]string{"key"}))

	// Assert
	require.ErrorIs(t, err, table.ErrInvalid)
}
