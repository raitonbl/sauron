package argo

import (
	"context"
	"testing"

	"github.com/cucumber/godog"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"

	"github.com/delfimarime/hecate/cli/pkg/sdk/kit/common/runs"
	"github.com/delfimarime/hecate/cli/pkg/sdk/kit/common/table"
	"github.com/delfimarime/hecate/cli/pkg/sdk/kit/common/watch"
	"github.com/delfimarime/hecate/cli/pkg/sdk/workflow"
)

var templates = []string{"ci", "release-main", "release-hotfix"}

func TestEngineWorkflowIsStarted(t *testing.T) {
	pushed := workflow.GitRef{Branch: "develop", SHA: "4f2a9c1", Event: workflow.EventPush}
	tests := []struct {
		name     string
		onCommit bool
		using    string
		params   *godog.Table
		want     []string
	}{
		{name: "on the branch", using: "ci", want: []string{"git-ref=develop"}},
		{name: "on the commit", using: "ci", onCommit: true, want: []string{"git-ref=4f2a9c1"}},
		{
			name:   "with parameters, in the table's order",
			using:  "c*",
			params: gherkinTable([]string{"name", "value"}, []string{"TARGET", "staging"}, []string{"DRY_RUN", "true"}),
			want:   []string{"git-ref=develop", "TARGET=staging", "DRY_RUN=true"},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Arrange
			e, c := newEngine(t)
			using(t, e, tt.using)
			recordRef(t, e, pushed)
			c.On("Templates", mock.Anything).Return(templates, nil)
			c.On("Submit", mock.Anything, "ci", tt.want).Return(wf(""), nil)
			start := e.WorkflowIsStartedOnBranch
			if tt.onCommit {
				start = e.WorkflowIsStartedOnCommit
			}
			ctx := t.Context()

			// Act
			got, err := start(ctx, tt.params)

			// Assert
			require.NoError(t, err)
			assert.Equal(t, ctx, got)
			name, known := e.Known()
			assert.True(t, known)
			assert.Equal(t, testWorkflow, name)
			assert.Equal(t, []Resource{{Kind: KindWorkflow, Name: testWorkflow}}, e.state.Resources())
		})
	}
}

func TestEngineWorkflowIsStartedRejections(t *testing.T) {
	tests := []struct {
		name     string
		onCommit bool
		ref      workflow.GitRef
		using    string
		params   *godog.Table
		setup    func(*MockBasedClient)
		wantErr  error
	}{
		{name: "no branch", wantErr: runs.ErrNoBranch},
		{name: "no commit", onCommit: true, ref: workflow.GitRef{Branch: "develop"}, wantErr: runs.ErrNoCommit},
		{name: "a bad table", ref: workflow.GitRef{Branch: "develop"}, params: gherkinTable([]string{"key"}), wantErr: table.ErrInvalid},
		{
			name:    "the parameters set the refParameter",
			ref:     workflow.GitRef{Branch: "develop"},
			params:  gherkinTable([]string{"name", "value"}, []string{testRef, "main"}),
			wantErr: ErrRefParameter,
		},
		{
			name:    "more than one template",
			ref:     workflow.GitRef{Branch: "develop"},
			setup:   func(c *MockBasedClient) { c.On("Templates", mock.Anything).Return(templates, nil) },
			wantErr: runs.ErrAmbiguousWorkflow,
		},
		{
			name:    "no template",
			ref:     workflow.GitRef{Branch: "develop"},
			using:   "deploy",
			setup:   func(c *MockBasedClient) { c.On("Templates", mock.Anything).Return(templates, nil) },
			wantErr: runs.ErrNoWorkflowMatches,
		},
		{
			name:    "the templates cannot be listed",
			ref:     workflow.GitRef{Branch: "develop"},
			setup:   func(c *MockBasedClient) { c.On("Templates", mock.Anything).Return(nil, errArgo) },
			wantErr: errArgo,
		},
		{
			name:  "the submission fails",
			ref:   workflow.GitRef{Branch: "develop"},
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
			e, c := newEngine(t)
			using(t, e, tt.using)
			recordRef(t, e, tt.ref)
			if tt.setup != nil {
				tt.setup(c)
			}
			start := e.WorkflowIsStartedOnBranch
			if tt.onCommit {
				start = e.WorkflowIsStartedOnCommit
			}

			// Act
			_, err := start(t.Context(), tt.params)

			// Assert
			require.ErrorIs(t, err, tt.wantErr)
			_, known := e.Known()
			assert.False(t, known)
			assert.Empty(t, e.state.Resources())
		})
	}
}

func TestEngineUserTriggersJob(t *testing.T) {
	approve := Node{ID: "a", DisplayName: "approve", Type: nodeSuspend, Phase: "Running"}
	tests := []struct {
		name    string
		params  *godog.Table
		node    Node
		setup   func(*MockBasedClient)
		wantErr error
	}{
		{
			name:  "resumes the waiting step",
			node:  approve,
			setup: func(c *MockBasedClient) { c.On("Resume", mock.Anything, testWorkflow, "a").Return(nil) },
		},
		{
			name:   "supplies the parameters first",
			params: gherkinTable([]string{"name", "value"}, []string{"approver", "qa"}),
			node:   approve,
			setup: func(c *MockBasedClient) {
				set := c.On("SetOutputs", mock.Anything, testWorkflow, "a", map[string]string{"approver": "qa"}).Return(nil)
				c.On("Resume", mock.Anything, testWorkflow, "a").Return(nil).NotBefore(set)
			},
		},
		{name: "the step never waits", node: pod("a", "approve", "Running"), wantErr: watch.ErrExpired},
		{
			name:   "the parameters cannot be set",
			params: gherkinTable([]string{"name", "value"}, []string{"approver", "qa"}),
			node:   approve,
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
				_, err := e.UserTriggersJob(ctx, "approve", tt.params)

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
