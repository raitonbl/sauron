// Package argo is the built-in Argo Workflows provider: an Engine that submits
// workflow templates through the Argo Server's REST API. It is an engine only: the
// repository holds the branches, commits and merge requests, and Argo never starts on
// a Git event. A workflow starts on the branch or the commit the repository recorded,
// passed to the template in its refParameter.
package argo

import (
	"errors"
	"fmt"

	"github.com/delfimarime/hecate/cli/pkg/kit/expect"
	"github.com/delfimarime/hecate/cli/pkg/kit/runs"
	"github.com/delfimarime/hecate/cli/pkg/plugin"
	"github.com/delfimarime/hecate/cli/pkg/workflow"
)

var (
	// ErrUnsupported is returned by a sentence Argo Workflows cannot carry out.
	ErrUnsupported = errors.New("argo: not supported")
	// ErrNotMet is returned by an expectation that does not hold.
	ErrNotMet = expect.ErrNotMet
)

// errStages is returned by a jobs table that checks a stage: Argo steps have none.
var errStages = fmt.Errorf("%w: Argo steps have no stage", ErrUnsupported)

// errCanceled is returned by an expectation of CANCELED: Argo reports a stopped
// workflow as failed.
var errCanceled = fmt.Errorf("%w: Argo reports a stopped workflow as FAILED, so it has no status", ErrUnsupported)

// Engine drives Argo Workflows: it implements workflow.Engine, and its negated form
// (Not) implements workflow.NegatedEngine. The workflow and job expectations come from
// expect.Expectations, reading Argo through source. A workflow is a Workflow submitted
// from a WorkflowTemplate; a job is one of its steps.
//
// A sentence that returns a context returns the one it was given, since godog refuses
// a nil one.
type Engine struct {
	runs.Core[string, runs.None]

	client Client
	shared plugin.EngineState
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
func NewEngine(client Client, shared plugin.EngineState, refParameter, workflows string) *Engine {
	e := &Engine{client: client, shared: shared, refParameter: refParameter, workflows: workflows, state: &State{}}
	e.Core = runs.NewCore(
		expect.New("argo", source{e},
			expect.WithoutStages(errStages),
			expect.WithoutStatuses(errCanceled, workflow.StatusCanceled),
		),
		runs.New[string, runs.None](recorder{e}, shared, runs.Config{Prefix: "argo"}),
	)
	return e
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

func (r recorder) Record(name string) {
	r.e.state.withResource(Resource{Kind: KindWorkflow, Name: name})
}

// Not returns the negated form of the expectations that have one: an Engine with the
// negated flag set, sharing the client and the state, so a negated expectation reads
// the same workflow. A value that is already negated is returned as it is.
func (e *Engine) Not() workflow.NegatedEngine {
	if e.IsNegated() {
		return e
	}
	n := *e
	n.Core = e.Negated() // Core.Negated: the expectations and the tracker
	return &n
}
