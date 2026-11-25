// Package argo is the built-in Argo Workflows provider: an Engine that submits workflow templates.
package argo

import (
	"context"
	"errors"
	"fmt"

	"github.com/delfimarime/sauron/cli/internal/integration/service"
	"github.com/delfimarime/sauron/cli/internal/integration/service/expect"
	"github.com/delfimarime/sauron/cli/internal/integration/service/lifecycle"
)

const providerName = "argo"

var ErrUnsupported = errors.New(providerName + ": not supported")

var errNoStages = fmt.Errorf("%w: Argo steps have no stage", ErrUnsupported)

// Argo reports a stopped workflow as failed.
var errCanceled = fmt.Errorf("%w: Argo reports a stopped workflow as FAILED, so it has no status", ErrUnsupported)

// A sentence that returns a context returns the one it was given, since the step runner refuses
// a nil one.
type Engine struct {
	expect.Expectations[string]
	*lifecycle.Runs[string, lifecycle.NoSearch]

	client       Client
	refParameter string
	// workflows is the web address of a workflow's page, once its name is appended.
	workflows string
	state     *state
}

type state struct {
	undo lifecycle.Undo
}

// A scenario gets a new value, so scenarios never share state.
func NewEngine(client Client, shared service.EngineState, refParameter, workflows string, opts ...expect.Option) *Engine {
	e := &Engine{client: client, refParameter: refParameter, workflows: workflows, state: &state{}}
	e.Runs = lifecycle.NewRuns[string](providerName, recorder{e}, shared)
	e.Expectations = expect.New[string](providerName, e.Runs, source{e}, shared, append([]expect.Option{
		expect.WithoutStages(errNoStages),
		expect.WithoutStatuses(errCanceled, service.StatusCanceled),
	}, opts...)...)
	return e
}

// It stops the workflows it submitted that are still running, the last first. It has no merge
// requests, so opts changes nothing.
func (e *Engine) Cleanup(ctx context.Context, opts lifecycle.UndoOptions) error {
	return e.state.undo.Run(ctx, opts)
}

// A Git event never submits a workflow, so the recorder is no lifecycle.RunFinder.
type recorder struct {
	e *Engine
}

// Require never fails: the client reaches its namespace from the start.
func (recorder) Require() error {
	return nil
}

// Record makes cleanup stop workflow name, unless it has finished by then.
func (r recorder) Record(name string) {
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
