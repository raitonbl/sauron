package argo

import (
	"context"
	"errors"
	"testing"
	"testing/synctest"
	"time"

	"github.com/cucumber/godog"
	messages "github.com/cucumber/messages/go/v34"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/delfimarime/hecate/cli/internal/integration/state"
	"github.com/delfimarime/hecate/cli/pkg/plugin"
	"github.com/delfimarime/hecate/cli/pkg/workflow"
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
	c := &MockBasedClient{}
	c.Test(t)
	t.Cleanup(func() { c.AssertExpectations(t) })
	return NewEngine(c, openState(t), testRef, "https://argo.local/workflows/ci/"), c
}

// newWorkflowEngine returns an Engine whose scenario submitted testWorkflow.
func newWorkflowEngine(t *testing.T) (*Engine, *MockBasedClient) {
	e, c := newEngine(t)
	require.NoError(t, e.Started(testWorkflow, "", ""))
	e.state.resources = nil // as if an earlier test step had created it
	return e, c
}

// using names the workflow template the scenario uses.
func using(t *testing.T, e *Engine, name string) {
	t.Helper()
	_, err := e.UsingWorkflow(t.Context(), name)
	require.NoError(t, err)
}

// recordRef records ref in the engine's shared state, as a repository does.
func recordRef(t *testing.T, e *Engine, ref plugin.GitRef) {
	t.Helper()
	s, ok := e.shared.(*state.State)
	require.True(t, ok)
	require.NoError(t, s.WithGitRef(ref))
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
func gherkinTable(rows ...[]string) *godog.Table {
	t := &godog.Table{}
	for _, r := range rows {
		row := &messages.PickleTableRow{}
		for _, v := range r {
			row.Cells = append(row.Cells, &messages.PickleTableCell{Value: v})
		}
		t.Rows = append(t.Rows, row)
	}
	return t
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
	negated := e.Not()

	// Assert
	assert.Implements(t, (*workflow.Engine)(nil), e)
	assert.Implements(t, (*workflow.NegatedEngine)(nil), negated)
}

func TestEngineNot(t *testing.T) {
	// Arrange
	e, _ := newWorkflowEngine(t)

	// Act
	n, ok := e.Not().(*Engine)

	// Assert
	require.True(t, ok)
	assert.True(t, n.IsNegated())
	assert.False(t, e.IsNegated(), "the positive form is left as it is")
	assert.Same(t, e.state, n.state, "both read the same workflow")
	assert.Same(t, n, n.Not(), "a negated value is itself")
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

func TestRecorder(t *testing.T) {
	// Arrange
	e, _ := newEngine(t)

	// Act
	err := recorder{e}.Require()
	recorder{e}.Record(testWorkflow)

	// Assert
	require.NoError(t, err)
	assert.Equal(t, []Resource{{Kind: KindWorkflow, Name: testWorkflow}}, e.state.Resources())
}

func TestEngineIgnoresGitEvents(t *testing.T) {
	// Arrange
	e, _ := newWorkflowEngine(t)
	recordRef(t, e, plugin.GitRef{Branch: "develop", SHA: "4f2a9c1", Event: plugin.EventPush})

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
