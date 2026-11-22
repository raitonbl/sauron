// Package runs follows the run a scenario's expectations refer to, for any engine: the
// one an action started, or the one the last Git event the repository recorded
// caused, found once it appears. It implements `using workflow` and, for a Git engine,
// `a workflow should be triggered`. A provider implements Recorder, or, for a Git
// engine, Finder, the search only it knows how to make; Tracker holds the rules.
package runs

import (
	"context"
	"errors"
	"fmt"

	"github.com/delfimarime/hecate/cli/internal/kit/expect"
	"github.com/delfimarime/hecate/cli/internal/kit/watch"
	"github.com/delfimarime/hecate/cli/internal/workflow"
	"github.com/delfimarime/hecate/plugin-sdk/pattern"
	"github.com/delfimarime/hecate/plugin-sdk/scenario"
)

var (
	// ErrNoWorkflow is returned by an expectation that runs before any action created
	// a workflow, or caused one.
	ErrNoWorkflow = errors.New("no workflow: no action has created or caused one yet")
	// ErrAmbiguousWorkflow is returned when more than one run matches: Hecate never
	// picks one.
	ErrAmbiguousWorkflow = errors.New("more than one workflow matches: name one with `using workflow`")
	// ErrNoWorkflowMatches is returned by a start when nothing it could start is the
	// workflow the scenario uses.
	ErrNoWorkflowMatches = errors.New("no workflow matches")
	// errOtherWorkflow is returned when an action starts a run that is not of the
	// workflow `using workflow` names.
	errOtherWorkflow = errors.New("the started run is not of the workflow the scenario uses")
	// errNotYet means the run the last action caused has not appeared yet; it is an
	// expect.errNotYet, so a watch keeps waiting on it.
	errNotYet = expect.NotYet("no workflow found yet")
)

// Run is a run that may be the workflow: its ID, and the name `using workflow` is
// matched against.
type Run[ID comparable] struct {
	ID   ID
	Name string
	// URL is its web page.
	URL string
}

// Recorder is what every provider does for Tracker. Its errors carry the provider's
// prefix.
type Recorder[ID comparable] interface {
	// Require fails when no run can be found at all, such as before the scenario named
	// its project.
	Require() error
	// Record notes a run the scenario caused, for cleanup.
	Record(id ID)
}

// Finder is the Recorder of a Git engine, whose runs Git events cause: Tracker follows
// the events the repository records and finds their runs. T is how the provider
// searches for the run an action caused.
type Finder[ID comparable, T any] interface {
	Recorder[ID]
	// Trigger returns how to find the run the Git event of ref caused.
	Trigger(ref scenario.GitRef) T
	// Find lists the runs the action of t may have caused, so far.
	Find(ctx context.Context, t T) ([]Run[ID], error)
}

// None is the trigger of the Tracker New returns, of an engine that Git events never
// start.
type None struct{}

// Config is how a provider's Tracker reports errors.
type Config struct {
	// Prefix names the provider in errors.
	Prefix string
}

// Tracker follows the run of one scenario, reading the Git ref the repository records
// in shared. A provider's engine embeds it.
type Tracker[ID comparable, T any] struct {
	cfg      Config
	recorder Recorder[ID]
	// finder is the recorder of a Tracker NewWithFinder returns; nil when Git events
	// start no run.
	finder Finder[ID, T]
	shared workflow.EngineState
	// run is the run the expectations refer to; known says whether there is one.
	run   ID
	known bool
	// trigger says how to find the run the last action caused, while it has not been
	// found. Nil once found, or when the action returned its run.
	trigger *T
	// seen is the last Git ref followed, or the one an action that started a run spent.
	seen scenario.GitRef
	// workflowName is the pattern `using workflow` names; empty when there is none.
	workflowName string
}

// New returns the Tracker of one scenario of an engine that Git events never start,
// recording runs through recorder.
func New[ID comparable](recorder Recorder[ID], shared workflow.EngineState, cfg Config) *Tracker[ID, None] {
	return &Tracker[ID, None]{cfg: cfg, recorder: recorder, shared: shared}
}

// NewWithFinder returns the Tracker of one scenario of a Git engine, recording runs
// and finding the ones Git events caused through finder.
func NewWithFinder[ID comparable, T any](finder Finder[ID, T], shared workflow.EngineState, cfg Config) *Tracker[ID, T] {
	return &Tracker[ID, T]{cfg: cfg, recorder: finder, finder: finder, shared: shared}
}

// UsingWorkflow implements `Given using workflow {{.name}}`: the name, a glob, selects
// the workflow among the runs an action caused, and what a start starts.
func (r *Tracker[ID, T]) UsingWorkflow(ctx context.Context, name string) (context.Context, error) {
	if err := pattern.ValidPattern(name); err != nil {
		return ctx, fmt.Errorf("%s: %w", r.cfg.Prefix, err)
	}
	r.workflowName = name
	return ctx, nil
}

// selects reports whether a run of the workflow named name is the workflow the
// scenario uses.
func (r *Tracker[ID, T]) selects(name string) bool {
	return r.workflowName == "" || pattern.Matches(r.workflowName, name)
}

// Started makes id, a run of the workflow name at url that an action returned, the run
// the expectations refer to, and spends the Git event before it. The run is recorded,
// and becomes the scenario's workflow, even when it is not of the workflow the scenario
// uses, which fails the action.
func (r *Tracker[ID, T]) Started(id ID, name, url string) error {
	r.spend()
	r.run, r.known, r.trigger = id, true, nil
	r.recorder.Record(id)
	if err := r.workflow(id, url); err != nil {
		return err
	}
	if !r.selects(name) {
		return fmt.Errorf("%s: %w: run %v is of %q, not %q", r.cfg.Prefix, errOtherWorkflow, id, name, r.workflowName)
	}
	return nil
}

// Expect makes the run t finds the one the expectations refer to, for an action that
// did not return it, and spends the Git event before it. Only a Finder can find it.
func (r *Tracker[ID, T]) Expect(t T) {
	r.spend()
	var zero ID
	r.run, r.known, r.trigger = zero, false, &t
}

// Require fails at once when no run can ever be found: the recorder cannot find any,
// or no action created or caused one.
func (r *Tracker[ID, T]) Require() error {
	r.follow()
	if err := r.recorder.Require(); err != nil {
		return err //nolint:wrapcheck // the recorder's own error, already prefixed
	}
	if !r.known && r.trigger == nil {
		return fmt.Errorf("%s: %w", r.cfg.Prefix, ErrNoWorkflow)
	}
	return nil
}

// Current returns the run the expectations refer to, looking once for the one the
// last action caused if it is not known yet. It returns ErrNotYet while that run has
// not appeared.
func (r *Tracker[ID, T]) Current(ctx context.Context) (ID, error) {
	var zero ID
	if err := r.Require(); err != nil {
		return zero, err
	}
	if r.known {
		return r.run, nil
	}
	if r.finder == nil {
		return zero, fmt.Errorf("%s: %w", r.cfg.Prefix, ErrNoWorkflow)
	}
	runs, err := r.finder.Find(ctx, *r.trigger)
	if err != nil {
		return zero, err //nolint:wrapcheck // the finder's own error, already prefixed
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
		r.run, r.known, r.trigger = found[0], true, nil
		r.recorder.Record(found[0])
		return found[0], r.workflow(found[0], runs[matching[0]].URL)
	default:
		return zero, fmt.Errorf("%s: %w: runs %v", r.cfg.Prefix, ErrAmbiguousWorkflow, found)
	}
}

// One returns the index of the one name that is the workflow the scenario uses, among
// what a start could start: workflow files, templates. It fails with
// ErrNoWorkflowMatches when there is none, and ErrAmbiguousWorkflow when there are
// several: Hecate never picks one.
func (r *Tracker[ID, T]) One(names []string) (int, error) {
	found := r.matching(names)
	switch len(found) {
	case 0:
		return 0, fmt.Errorf("%s: %w: %q", r.cfg.Prefix, ErrNoWorkflowMatches, r.workflowName)
	case 1:
		return found[0], nil
	default:
		matched := make([]string, len(found))
		for i, f := range found {
			matched[i] = names[f]
		}
		return 0, fmt.Errorf("%s: %w: %q", r.cfg.Prefix, ErrAmbiguousWorkflow, matched)
	}
}

// matching returns the indexes of the names that are the workflow the scenario uses.
func (r *Tracker[ID, T]) matching(names []string) []int {
	var found []int
	for i, n := range names {
		if r.selects(n) {
			found = append(found, i)
		}
	}
	return found
}

// Known returns the run the expectations refer to without looking for it, and
// whether there is one.
func (r *Tracker[ID, T]) Known() (ID, bool) {
	return r.run, r.known
}

// WorkflowShouldBeTriggered implements `Then a workflow should be triggered`.
func (r *Tracker[ID, T]) WorkflowShouldBeTriggered(ctx context.Context) error {
	return r.workflowShouldBeTriggered(ctx, true)
}

// NoWorkflowShouldBeTriggered implements `Then no workflow should be triggered`, which
// holds if none appears before ctx ends.
func (r *Tracker[ID, T]) NoWorkflowShouldBeTriggered(ctx context.Context) error {
	return r.workflowShouldBeTriggered(ctx, false)
}

func (r *Tracker[ID, T]) workflowShouldBeTriggered(ctx context.Context, want bool) error {
	if err := r.Require(); err != nil {
		return err
	}
	err := expect.Await(ctx, r.Current, func(id ID) (string, bool, error) {
		if !want {
			return "", false, fmt.Errorf("%w: run %v was triggered", expect.ErrNotMet, id)
		}
		return "", true, nil
	})
	if err == nil || !want && errors.Is(err, watch.ErrExpired) {
		return nil
	}
	return fmt.Errorf("%s: %w", r.cfg.Prefix, err)
}

// workflow records the run id, at url, as the scenario's workflow.
func (r *Tracker[ID, T]) workflow(id ID, url string) error {
	if err := r.shared.WithWorkflow(scenario.Workflow{ID: fmt.Sprint(id), URL: url}); err != nil {
		return fmt.Errorf("%s: %w", r.cfg.Prefix, err)
	}
	return nil
}

// GitRef reads what the repository worked on from the scenario's State.
func (r *Tracker[ID, T]) GitRef() scenario.GitRef {
	ref, _ := r.shared.GitRef()
	return ref
}

// follow makes the run the last Git event caused the one the expectations refer to,
// when the repository recorded an event the tracker has not followed yet. Without a
// Finder, Git events start no run.
func (r *Tracker[ID, T]) follow() {
	if r.finder == nil {
		return
	}
	ref := r.GitRef()
	if ref.Event == scenario.EventNone || ref == r.seen {
		return
	}
	r.seen = ref
	t := r.finder.Trigger(ref)
	var zero ID
	r.run, r.known, r.trigger = zero, false, &t
}

// spend marks the Git event the repository recorded as followed.
func (r *Tracker[ID, T]) spend() {
	r.seen = r.GitRef()
}
