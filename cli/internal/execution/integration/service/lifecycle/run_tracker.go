package lifecycle

import (
	"context"
	"errors"
	"fmt"

	"github.com/raitonbl/sauron/plugin-sdk/pkg/watch"
	"github.com/raitonbl/sauron/plugin-sdk/step"

	"github.com/raitonbl/sauron/cli/internal/execution/integration/service"
)

var (
	ErrNoWorkflow        = errors.New("no workflow: no action has created or caused one yet")
	ErrAmbiguousWorkflow = errors.New("more than one workflow matches: name one with `using workflow`")
	ErrNoWorkflowMatches = errors.New("no workflow matches")
	errOtherWorkflow     = errors.New("the started run is not of the workflow the scenario uses")
	errNotYet            = watch.NotYet("no workflow found yet")
)

type RunCandidate[ID comparable] struct {
	ID   ID
	Name string
	URL  string
}

// The errors of a RunRecorder carry the provider's prefix.
type RunRecorder[ID comparable] interface {
	// It fails when no run can be found at all, such as before the scenario named its
	// project.
	Require() error
	// Notes a run the scenario caused, for cleanup.
	Record(id ID)
}

// For a Git engine, whose runs Git events cause.
type RunFinder[ID comparable, Query any] interface {
	RunRecorder[ID]
	QueryFor(ref step.GitRef) Query
	Find(ctx context.Context, t Query) ([]RunCandidate[ID], error)
}

type NoQuery struct{}

type RunTracker[ID comparable, Query any] struct {
	prefix   string
	recorder RunRecorder[ID]
	// nil when Git events start no run.
	finder RunFinder[ID, Query]
	state  service.EngineState
	run    ID
	known  bool
	// Nil once the run is found, or when the action returned it.
	pendingQuery *Query
	// The last Git ref followed, or the one an action that started a run spent.
	handledGitRef step.GitRef
	workflowGlob  *step.Glob
}

func NewRunTracker[ID comparable](prefix string, recorder RunRecorder[ID], state service.EngineState) *RunTracker[ID, NoQuery] {
	return &RunTracker[ID, NoQuery]{prefix: prefix, recorder: recorder, state: state}
}

func NewRunTrackerWithFinder[ID comparable, Query any](prefix string, finder RunFinder[ID, Query], state service.EngineState) *RunTracker[ID, Query] {
	return &RunTracker[ID, Query]{prefix: prefix, recorder: finder, finder: finder, state: state}
}

// An empty glob selects none, so every run matches.
func (r *RunTracker[ID, Query]) UsingWorkflow(ctx context.Context, workflow step.Glob) (context.Context, error) {
	r.workflowGlob = nil
	if workflow.String() != "" {
		r.workflowGlob = &workflow
	}
	return ctx, nil
}

func (r *RunTracker[ID, Query]) selects(name string) bool {
	return r.workflowGlob == nil || r.workflowGlob.Match(name)
}

func (r *RunTracker[ID, Query]) workflowGlobText() string {
	if r.workflowGlob == nil {
		return ""
	}
	return r.workflowGlob.String()
}

// The run is recorded, and becomes the scenario's workflow, even when it is not of the
// workflow the scenario uses, which fails the action.
func (r *RunTracker[ID, Query]) RunStarted(id ID, name, url string) error {
	r.markGitEventHandled()
	r.runFound(id)
	if err := r.recordWorkflow(id, url); err != nil {
		return err
	}
	if !r.selects(name) {
		return fmt.Errorf("%s: %w: run %v is of %q, not %q", r.prefix, errOtherWorkflow, id, name, r.workflowGlobText())
	}
	return nil
}

// Spends the Git event before the run; only a RunFinder can find it.
func (r *RunTracker[ID, Query]) SearchForRun(t Query) {
	r.markGitEventHandled()
	r.searchWith(t)
}

// It fails when no run can ever be found: the recorder cannot find any, or no action
// created or caused one.
func (r *RunTracker[ID, Query]) RequireRun() error {
	r.followNewGitEvent()
	if err := r.recorder.Require(); err != nil {
		return err
	}
	if !r.known && r.pendingQuery == nil {
		return fmt.Errorf("%s: %w", r.prefix, ErrNoWorkflow)
	}
	return nil
}

// It looks once for the run the last action caused, and returns ErrNotYet while that run
// has not appeared.
func (r *RunTracker[ID, Query]) CurrentRun(ctx context.Context) (ID, error) {
	var zero ID
	if err := r.RequireRun(); err != nil {
		return zero, err
	}
	if r.known {
		return r.run, nil
	}
	if r.finder == nil {
		return zero, fmt.Errorf("%s: %w", r.prefix, ErrNoWorkflow)
	}
	runs, err := r.finder.Find(ctx, *r.pendingQuery)
	if err != nil {
		return zero, err
	}
	names := make([]string, len(runs))
	for i, run := range runs {
		names[i] = run.Name
	}
	var found []ID
	matching := r.matching(names)
	for _, i := range matching {
		found = append(found, runs[i].ID)
	}
	switch len(found) {
	case 0:
		return zero, errNotYet
	case 1:
		r.runFound(found[0])
		return found[0], r.recordWorkflow(found[0], runs[matching[0]].URL)
	default:
		return zero, fmt.Errorf("%s: %w: runs %v", r.prefix, ErrAmbiguousWorkflow, found)
	}
}

func (r *RunTracker[ID, Query]) IndexOfUsedWorkflow(names []string) (int, error) {
	found := r.matching(names)
	switch len(found) {
	case 0:
		return 0, fmt.Errorf("%s: %w: %q", r.prefix, ErrNoWorkflowMatches, r.workflowGlobText())
	case 1:
		return found[0], nil
	default:
		matched := make([]string, len(found))
		for i, f := range found {
			matched[i] = names[f]
		}
		return 0, fmt.Errorf("%s: %w: %q", r.prefix, ErrAmbiguousWorkflow, matched)
	}
}

func (r *RunTracker[ID, Query]) matching(names []string) []int {
	var found []int
	for i, n := range names {
		if r.selects(n) {
			found = append(found, i)
		}
	}
	return found
}

// A test seam: the providers' tests read it, nothing else does.
func (r *RunTracker[ID, Query]) KnownRun() (ID, bool) {
	return r.run, r.known
}

func (r *RunTracker[ID, Query]) recordWorkflow(id ID, url string) error {
	if err := r.state.SetWorkflow(step.Workflow{ID: fmt.Sprint(id), URL: url}); err != nil {
		return fmt.Errorf("%s: %w", r.prefix, err)
	}
	return nil
}

func (r *RunTracker[ID, Query]) GitRef() step.GitRef {
	ref, _ := r.state.GitRef()
	return ref
}

// The run of a Git event the repository recorded since the last look becomes the one
// searched for.
func (r *RunTracker[ID, Query]) followNewGitEvent() {
	if r.finder == nil {
		return
	}
	ref := r.GitRef()
	if ref.Event == step.EventNone || ref == r.handledGitRef {
		return
	}
	r.handledGitRef = ref
	r.searchWith(r.finder.QueryFor(ref))
}

func (r *RunTracker[ID, Query]) runFound(id ID) {
	r.run, r.known, r.pendingQuery = id, true, nil
	r.recorder.Record(id)
}

func (r *RunTracker[ID, Query]) searchWith(t Query) {
	var zero ID
	r.run, r.known, r.pendingQuery = zero, false, &t
}

func (r *RunTracker[ID, Query]) markGitEventHandled() {
	r.handledGitRef = r.GitRef()
}
