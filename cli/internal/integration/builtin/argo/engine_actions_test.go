package argo

import (
	"context"
	"testing"

	"github.com/cucumber/godog"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"

	"github.com/delfimarime/hecate/cli/pkg/kit/runs"
	"github.com/delfimarime/hecate/cli/pkg/kit/table"
	"github.com/delfimarime/hecate/cli/pkg/kit/watch"
	"github.com/delfimarime/hecate/cli/pkg/plugin"

	"github.com/delfimarime/hecate/cli/pkg/workflow"
)

var templates = []string{"ci", "release-main", "release-hotfix"}

func TestEngineWorkflowIsStarted(t *testing.T) {
	pushed := plugin.GitRef{Branch: "develop", SHA: "4f2a9c1", Event: plugin.EventPush}
	tests := []struct {
		name      string
		onCommit  bool
		using     string
		variables *godog.Table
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
			e, c := newEngine(t)
			using(t, e, tt.using)
			recordRef(t, e, pushed)
			c.On("Templates", mock.Anything).Return(templates, nil)
			c.On("Submit", mock.Anything, "ci", tt.want).Return(wf(""), nil)
			start := e.startOnBranch
			if tt.onCommit {
				start = e.startOnCommit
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
			assert.Equal(t, []Resource{{Kind: KindWorkflow, Name: testWorkflow}}, e.state.Resources())
		})
	}
}

func TestEngineWorkflowIsStartedRejections(t *testing.T) {
	tests := []struct {
		name      string
		onCommit  bool
		ref       plugin.GitRef
		using     string
		variables *godog.Table
		setup     func(*MockBasedClient)
		wantErr   error
	}{
		{name: "no branch", wantErr: runs.ErrNoBranch},
		{name: "no commit", onCommit: true, ref: plugin.GitRef{Branch: "develop"}, wantErr: runs.ErrNoCommit},
		{name: "a bad table", ref: plugin.GitRef{Branch: "develop"}, variables: gherkinTable([]string{"key"}), wantErr: table.ErrInvalid},
		{
			name:      "the parameters set the refParameter",
			ref:       plugin.GitRef{Branch: "develop"},
			variables: gherkinTable([]string{"name", "value"}, []string{testRef, "main"}),
			wantErr:   ErrRefParameter,
		},
		{
			name:    "more than one template",
			ref:     plugin.GitRef{Branch: "develop"},
			setup:   func(c *MockBasedClient) { c.On("Templates", mock.Anything).Return(templates, nil) },
			wantErr: runs.ErrAmbiguousWorkflow,
		},
		{
			name:    "no template",
			ref:     plugin.GitRef{Branch: "develop"},
			using:   "deploy",
			setup:   func(c *MockBasedClient) { c.On("Templates", mock.Anything).Return(templates, nil) },
			wantErr: runs.ErrNoWorkflowMatches,
		},
		{
			name:    "the templates cannot be listed",
			ref:     plugin.GitRef{Branch: "develop"},
			setup:   func(c *MockBasedClient) { c.On("Templates", mock.Anything).Return(nil, errArgo) },
			wantErr: errArgo,
		},
		{
			name:  "the submission fails",
			ref:   plugin.GitRef{Branch: "develop"},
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
			start := e.startOnBranch
			if tt.onCommit {
				start = e.startOnCommit
			}

			// Act
			_, err := start(t.Context(), tt.variables)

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
		name      string
		variables *godog.Table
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
				_, err := triggerJob(ctx, e, "approve", tt.variables)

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
	_, err := e.UserTriggersJobWithVariables(t.Context(), "approve", gherkinTable([]string{"key"}))

	// Assert
	require.ErrorIs(t, err, table.ErrInvalid)
}

// triggerJob triggers job through the sentence a scenario would use: the one with the
// variables table when there is one.
func triggerJob(ctx context.Context, e workflow.Engine, job string, variables *godog.Table) (context.Context, error) {
	if variables == nil {
		return e.UserTriggersJob(ctx, job)
	}
	return e.UserTriggersJobWithVariables(ctx, job, variables)
}
