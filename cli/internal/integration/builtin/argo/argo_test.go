package argo

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"

	"github.com/delfimarime/sauron/cli/internal/integration/service"
	"github.com/delfimarime/sauron/cli/internal/integration/service/lifecycle"
	"github.com/delfimarime/sauron/plugin-sdk/step"
)

func TestContracts(t *testing.T) {
	// Arrange
	client, s := &MockBasedClient{}, openState(t)

	// Act
	e := NewEngine(client, s, testRef, "https://argo.local/workflows/ci/")

	// Assert
	assert.Implements(t, (*service.Engine)(nil), e)
}

func TestEngineRejectsCanceled(t *testing.T) {
	// Arrange
	// No call is expected: Argo has no such status.
	e, _ := newWorkflowEngine(t)

	// Act
	err := e.WorkflowStatusShouldBe(t.Context(), "CANCELED")

	// Assert
	require.ErrorIs(t, err, ErrUnsupported)
}

func TestEngineRejectsAStage(t *testing.T) {
	// Arrange
	e, _ := newWorkflowEngine(t)

	// Act
	err := e.JobsShouldBe(t.Context(), []service.JobRow{{Name: "build", Stage: "test"}})

	// Assert
	require.ErrorIs(t, err, ErrUnsupported)
}

func TestRecorderRequire(t *testing.T) {
	// Arrange
	e, _ := newEngine(t)

	// Act
	err := recorder{e}.Require()

	// Assert
	require.NoError(t, err)
}

func TestRecorderRecordUndoesTheRunningWorkflow(t *testing.T) {
	tests := []struct {
		name    string
		setup   func(c *MockBasedClient)
		wantErr error
	}{
		{
			name: "a running workflow is stopped",
			setup: func(c *MockBasedClient) {
				c.On("Workflow", mock.Anything, testWorkflow).Return(wf("Running"), nil)
				c.On("Stop", mock.Anything, testWorkflow).Return(nil)
			},
		},
		{
			name: "a workflow not started yet is stopped",
			setup: func(c *MockBasedClient) {
				c.On("Workflow", mock.Anything, testWorkflow).Return(wf(""), nil)
				c.On("Stop", mock.Anything, testWorkflow).Return(nil)
			},
		},
		{
			name:  "a finished workflow is left alone",
			setup: func(c *MockBasedClient) { c.On("Workflow", mock.Anything, testWorkflow).Return(wf("Failed"), nil) },
		},
		{
			name:    "the workflow cannot be read",
			setup:   func(c *MockBasedClient) { c.On("Workflow", mock.Anything, testWorkflow).Return(nil, errBoom) },
			wantErr: errBoom,
		},
		{
			name: "the workflow cannot be stopped",
			setup: func(c *MockBasedClient) {
				c.On("Workflow", mock.Anything, testWorkflow).Return(wf("Running"), nil)
				c.On("Stop", mock.Anything, testWorkflow).Return(errBoom)
			},
			wantErr: errBoom,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Arrange
			e, c := newEngine(t)
			recorder{e}.Record(testWorkflow)
			tt.setup(c)

			// Act
			err := e.Cleanup(t.Context(), lifecycle.UndoOptions{})

			// Assert
			require.ErrorIs(t, err, tt.wantErr)
		})
	}
}

func TestEngineIgnoresGitEvents(t *testing.T) {
	// Arrange
	s := openState(t)
	e, _ := newEngineOn(t, s)
	require.NoError(t, e.Started(testWorkflow, "", ""))
	require.NoError(t, s.WithGitRef(step.GitRef{Branch: "develop", SHA: "4f2a9c1", Event: step.EventPush}))

	// Act
	err := e.Require()

	// Assert
	require.NoError(t, err)
	name, _ := e.Known()
	assert.Equal(t, testWorkflow, name, "a push submits no workflow")
}
