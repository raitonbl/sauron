// Package argo is the built-in Argo Workflows provider: an Engine that submits
// workflow templates through the Argo Server's REST API. It is an engine only: the
// repository holds the branches, commits and merge requests, and Argo never starts on
// a Git event. A workflow starts on the branch or the commit the repository recorded,
// passed to the template in its refParameter.
package argo

import (
	"context"
	"errors"
	"fmt"

	"github.com/delfimarime/hecate/cli/internal/integration/provider"
	"github.com/delfimarime/hecate/cli/internal/integration/provider/expect"
	"github.com/delfimarime/hecate/cli/internal/integration/provider/runs"
	"github.com/delfimarime/hecate/cli/internal/integration/provider/undo"
)

// ErrUnsupported is returned by a sentence Argo Workflows cannot carry out.
var ErrUnsupported = errors.New("argo: not supported")

// errStages is returned by a jobs table that checks a stage: Argo steps have none.
var errStages = fmt.Errorf("%w: Argo steps have no stage", ErrUnsupported)

// errCanceled is returned by an expectation of CANCELED: Argo reports a stopped
// workflow as failed.
var errCanceled = fmt.Errorf("%w: Argo reports a stopped workflow as FAILED, so it has no status", ErrUnsupported)

// Engine drives Argo Workflows: it implements provider.Engine. The workflow and job
// expectations come from expect.Expectations, on the run the runs.Tracker locates,
// reading Argo through source. A workflow is a Workflow submitted from a
// WorkflowTemplate; a job is one of its steps.
//
// A sentence that returns a context returns the one it was given, since the step runner refuses
// a nil one.
type Engine struct {
	expect.Expectations[string]
	*runs.Tracker[string, runs.None]

	client Client
	// refParameter is the template parameter that receives the Git ref.
	refParameter string
	// workflows is the web address of the namespace's workflows, a workflow's page
	// once its name is appended.
	workflows string
	state     *State
}

// NewEngine returns an Engine that reaches Argo through client, reads the Git ref the
// repository recorded in shared, and passes it to templates in refParameter. A
// workflow's page is at workflows followed by its name. A scenario gets a new value,
// so scenarios never share state.
func NewEngine(client Client, shared provider.EngineState, refParameter, workflows string) *Engine {
	e := &Engine{client: client, refParameter: refParameter, workflows: workflows, state: &State{}}
	e.Tracker = runs.New[string](recorder{e}, shared, runs.Config{Prefix: "argo"})
	e.Expectations = expect.New[string]("argo", e.Tracker, source{e},
		expect.WithoutStages(errStages),
		expect.WithoutStatuses(errCanceled, provider.StatusCanceled),
	)
	return e
}

// Cleanup undoes what the scenario created: it stops the workflows it submitted that
// are still running, the last first. It has no merge requests, so opts changes nothing.
func (e *Engine) Cleanup(ctx context.Context, opts undo.Options) error {
	return e.state.undo.Run(ctx, opts)
}

// recorder records the workflows the scenario submits, for the engine's runs.Tracker.
// A Git event never submits one, so it is no runs.Finder.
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
			return err //nolint:wrapcheck // the client's own error, already prefixed
		}
		if st, err := toStatus(w.Status.Phase, false); err == nil && st.IsFinal() {
			return nil
		}
		return r.e.client.Stop(ctx, name) //nolint:wrapcheck // the client's own error, already prefixed
	})
}
