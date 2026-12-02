// Package argo is the built-in Argo Workflows provider: an Engine that submits workflow templates.
package argo

import (
	"context"
	"errors"
	"fmt"

	"github.com/raitonbl/sauron/cli/internal/execution/integration/service"
	"github.com/raitonbl/sauron/cli/internal/execution/integration/service/expect"
	"github.com/raitonbl/sauron/cli/internal/execution/integration/service/lifecycle"
)

const providerName = "argo"

var errUnsupported = errors.New(providerName + ": not supported")

var errNoStages = fmt.Errorf("%w: Argo steps have no stage", errUnsupported)

var errCanceled = fmt.Errorf("%w: Argo reports a stopped workflow as FAILED, so it has no status", errUnsupported)

// A sentence that returns a context returns the one it was given, since the step runner refuses
// a nil one.
type Engine struct {
	expect.Expectations[string]
	*lifecycle.RunTracker[string, lifecycle.NoQuery]

	client       Client
	refParameter string
	workflowsURL string
	state        *state
}

type state struct {
	undo lifecycle.UndoStack
}

// A scenario gets a new value, so scenarios never share state.
func NewEngine(client Client, shared service.EngineState, refParameter, workflowsURL string, opts ...expect.Option) *Engine {
	e := &Engine{client: client, refParameter: refParameter, workflowsURL: workflowsURL, state: &state{}}
	e.RunTracker = lifecycle.NewRunTracker[string](providerName, runRecorder{e}, shared)
	e.Expectations = expect.New[string](providerName, e.RunTracker, runSource{e}, shared, append([]expect.Option{
		expect.WithoutStages(errNoStages),
		expect.WithoutStatuses(errCanceled, service.StatusCanceled),
	}, opts...)...)
	return e
}

// Stops its still-running workflows, the last first; opts changes nothing: Argo has no merge requests.
func (e *Engine) Cleanup(ctx context.Context, opts lifecycle.UndoOptions) error {
	return e.state.undo.Run(ctx, opts)
}

// A Git event never submits a workflow, so the runRecorder is no lifecycle.RunFinder.
type runRecorder struct {
	e *Engine
}

// Never fails: the client reaches its namespace from the start.
func (runRecorder) Require() error {
	return nil
}

// Makes cleanup stop workflow name, unless it has finished by then.
func (r runRecorder) Record(name string) {
	r.e.state.undo.Push(func(ctx context.Context) error {
		w, err := r.e.client.Workflow(ctx, name)
		if err != nil {
			return err
		}
		if st, err := toStatus(w.Status.Phase, false); err == nil && st.IsFinal() {
			return nil
		}
		return r.e.client.Stop(ctx, name)
	})
}
