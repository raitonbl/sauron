package argo

import (
	"context"
	"errors"
	"testing"
	"testing/synctest"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/delfimarime/sauron/cli/internal/integration/runtime"
	"github.com/delfimarime/sauron/cli/internal/integration/service/lifecycle"
	"github.com/delfimarime/sauron/plugin-sdk/step"
)

const (
	testWorkflow = "ci-x7k2p"
	testRef      = "git-ref"
)

var (
	errBoom = errors.New("boom")
	start   = time.Date(2026, 11, 21, 10, 0, 0, 0, time.UTC)
)

// at returns a time some minutes after start.
func at(minutes int) *time.Time {
	t := start.Add(time.Duration(minutes) * time.Minute)
	return &t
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

func openState(t *testing.T) *runtime.State {
	t.Helper()
	s := runtime.NewState()
	s.WithDir(t.TempDir())
	s.Open()
	return s
}

// newEngine returns an Engine on a client mock that expects only what each test
// sets, with no workflow yet.
func newEngine(t *testing.T) (*Engine, *MockBasedClient) {
	return newEngineOn(t, openState(t))
}

func newEngineOn(t *testing.T, s *runtime.State) (*Engine, *MockBasedClient) {
	c := &MockBasedClient{}
	c.Test(t)
	t.Cleanup(func() { c.AssertExpectations(t) })
	return NewEngine(c, s, testRef, "https://argo.local/workflows/ci/"), c
}

func newWorkflowEngine(t *testing.T) (*Engine, *MockBasedClient) {
	e, c := newEngine(t)
	require.NoError(t, e.Started(testWorkflow, "", ""))
	e.state.undo = lifecycle.Undo{} // as if an earlier test step had created it
	return e, c
}

// using names the workflow template the scenario uses, unless name is empty.
func using(t *testing.T, e *Engine, name string) {
	t.Helper()
	if name == "" {
		return
	}
	g, err := step.ParseGlob(name)
	require.NoError(t, err)
	_, err = e.UsingWorkflow(t.Context(), g)
	require.NoError(t, err)
}

// wf is testWorkflow in phase, with nodes keyed by their IDs.
func wf(phase string, nodes ...Node) *Workflow {
	w := &Workflow{Metadata: Metadata{Name: testWorkflow}, Status: WorkflowStatus{Phase: phase, Nodes: map[string]Node{}}}
	for _, n := range nodes {
		w.Status.Nodes[n.ID] = n
	}
	return w
}

func pod(id, name, phase string) Node {
	return Node{ID: id, Name: testWorkflow + "." + name, DisplayName: name, Type: nodePod, Phase: phase, TemplateName: name}
}
