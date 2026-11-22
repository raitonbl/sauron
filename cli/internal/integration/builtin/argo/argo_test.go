package argo

import (
	"context"
	"errors"
	"testing"
	"testing/synctest"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"

	"github.com/delfimarime/hecate/cli/internal/integration/state"
	"github.com/delfimarime/hecate/cli/internal/kit/undo"
	"github.com/delfimarime/hecate/cli/internal/workflow"
	"github.com/delfimarime/hecate/plugin-sdk/notation"
	"github.com/delfimarime/hecate/plugin-sdk/scenario"
)

const (
	testWorkflow = "ci-x7k2p"
	testRef      = "git-ref"
)

var (
	errArgo = errors.New("argo: the Argo Server failed the call: 500")
	start   = time.Date(2026, 11, 21, 10, 0, 0, 0, time.UTC)
)

// at returns a time some minutes after start.
func at(minutes int) *time.Time {
	t := start.Add(time.Duration(minutes) * time.Minute)
	return &t
}

// newEngine returns an Engine on a client mock that expects only what each test
// sets, with no workflow yet.
func newEngine(t *testing.T) (*Engine, *MockBasedClient) {
	return newEngineOn(t, openState(t))
}

// newEngineOn is newEngine on the scenario State s.
func newEngineOn(t *testing.T, s *state.State) (*Engine, *MockBasedClient) {
	c := &MockBasedClient{}
	c.Test(t)
	t.Cleanup(func() { c.AssertExpectations(t) })
	return NewEngine(c, s, testRef, "https://argo.local/workflows/ci/"), c
}

// newWorkflowEngine returns an Engine whose scenario submitted testWorkflow.
func newWorkflowEngine(t *testing.T) (*Engine, *MockBasedClient) {
	e, c := newEngine(t)
	require.NoError(t, e.Started(testWorkflow, "", ""))
	e.state.undo = undo.Stack{} // as if an earlier test step had created it
	return e, c
}

// using names the workflow template the scenario uses.
func using(t *testing.T, e *Engine, name string) {
	t.Helper()
	_, err := e.UsingWorkflow(t.Context(), name)
	require.NoError(t, err)
}

// inBubble runs f on a fake clock, with a ctx that ends after a minute, so watches
// finish at once.
func inBubble(t *testing.T, f func(t *testing.T, ctx context.Context)) {
	t.Helper()
	synctest.Test(t, func(t *testing.T) {
		ctx, cancel := context.WithTimeout(t.Context(), time.Minute)
		defer cancel()
		f(t, ctx)
	})
}

// gherkinTable builds a sentence table from its rows, the header first.
func gherkinTable(rows ...[]string) notation.Table {
	return notation.Table{Header: rows[0], Rows: rows[1:]}
}

// wf is testWorkflow in phase, with nodes keyed by their IDs.
func wf(phase string, nodes ...Node) *Workflow {
	w := &Workflow{Metadata: Metadata{Name: testWorkflow}, Status: WorkflowStatus{Phase: phase, Nodes: map[string]Node{}}}
	for _, n := range nodes {
		w.Status.Nodes[n.ID] = n
	}
	return w
}

// pod is a step run in a pod, named name, in phase.
func pod(id, name, phase string) Node {
	return Node{ID: id, Name: testWorkflow + "." + name, DisplayName: name, Type: nodePod, Phase: phase, TemplateName: name}
}

func TestEngineImplementsTheContract(t *testing.T) {
	// Arrange
	e, _ := newEngine(t)

	// Act
	var got any = e

	// Assert
	assert.Implements(t, (*workflow.Engine)(nil), got)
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
	err := e.JobsShouldBe(t.Context(), gherkinTable([]string{"name", "stage"}, []string{"build", "test"}))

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
			setup:   func(c *MockBasedClient) { c.On("Workflow", mock.Anything, testWorkflow).Return(nil, errArgo) },
			wantErr: errArgo,
		},
		{
			name: "the workflow cannot be stopped",
			setup: func(c *MockBasedClient) {
				c.On("Workflow", mock.Anything, testWorkflow).Return(wf("Running"), nil)
				c.On("Stop", mock.Anything, testWorkflow).Return(errArgo)
			},
			wantErr: errArgo,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Arrange
			e, c := newEngine(t)
			recorder{e}.Record(testWorkflow)
			tt.setup(c)

			// Act
			err := e.Cleanup(t.Context())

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
	require.NoError(t, s.WithGitRef(scenario.GitRef{Branch: "develop", SHA: "4f2a9c1", Event: scenario.EventPush}))

	// Act
	err := e.Require()

	// Assert
	require.NoError(t, err)
	name, _ := e.Known()
	assert.Equal(t, testWorkflow, name, "a push submits no workflow")
}

// openState returns a scenario's State, open as while a step runs.
func openState(t *testing.T) *state.State {
	t.Helper()
	s := state.New()
	require.NoError(t, s.Open())
	return s
}
