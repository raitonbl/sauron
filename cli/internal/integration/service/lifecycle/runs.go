package lifecycle

import (
	"context"
	"errors"
	"fmt"

	"github.com/delfimarime/sauron/cli/internal/integration/service"
	"github.com/delfimarime/sauron/plugin-sdk/pkg/watch"
	"github.com/delfimarime/sauron/plugin-sdk/step"
)

var (
	// ErrNoWorkflow is returned by an expectation that runs before any action created
	// a workflow, or caused one.
	ErrNoWorkflow = errors.New("no workflow: no action has created or caused one yet")
	// ErrAmbiguousWorkflow is returned when more than one run matches: Sauron never
	// picks one.
	ErrAmbiguousWorkflow = errors.New("more than one workflow matches: name one with `using workflow`")
	// ErrNoWorkflowMatches is returned by a start when nothing it could start is the
	// workflow the scenario uses.
	ErrNoWorkflowMatches = errors.New("no workflow matches")
	// errOtherWorkflow is returned when an action starts a run that is not of the
	// workflow `using workflow` names.
	errOtherWorkflow = errors.New("the started run is not of the workflow the scenario uses")
	// errNotYet means the run the last action caused has not appeared yet; it is a
	// watch.ErrNotYet, so a watch keeps waiting on it.
	errNotYet = watch.NotYet("no workflow found yet")
)

// RunCandidate is a run that may be the workflow: its ID, and the name `using workflow`
// is matched against.
type RunCandidate[ID comparable] struct {
	ID   ID
	Name string
	// URL is its web page.
	URL string
}

// RunRecorder is what every provider does for Runs. Its errors carry the provider's
// prefix.
type RunRecorder[ID comparable] interface {
	// Require fails when no run can be found at all, such as before the scenario named
	// its project.
	Require() error
	// Record notes a run the scenario caused, for cleanup.
	Record(id ID)
}

// RunFinder is the RunRecorder of a Git engine, whose runs Git events cause: Runs follows
// the events the repository records and finds their runs. T is how the provider
// searches for the run an action caused.
type RunFinder[ID comparable, T any] interface {
	RunRecorder[ID]
	// Search returns how to find the run the Git event of ref caused.
	Search(ref step.GitRef) T
	// Find lists the runs the action of t may have caused, so far.
	Find(ctx context.Context, t T) ([]RunCandidate[ID], error)
}

// NoSearch is the search of the Runs NewRuns returns, of an engine that Git events never
// start.
type NoSearch struct{}

// RunsConfig is how a provider's Runs reports errors.
type RunsConfig struct {
	// Prefix names the provider in errors.
	Prefix string
}

// Runs follows the run of one scenario, reading the Git ref the repository records
// in shared. A provider's engine embeds it.
type Runs[ID comparable, T any] struct {
	cfg      RunsConfig
	recorder RunRecorder[ID]
	// finder is the recorder of a Runs NewRunsWithFinder returns; nil when Git events
	// start no run.
	finder RunFinder[ID, T]
	shared service.EngineState
	// run is the run the expectations refer to; known says whether there is one.
	run   ID
	known bool
	// search says how to find the run the last action caused, while it has not been
	// found. Nil once found, or when the action returned its run.
	search *T
	// seen is the last Git ref followed, or the one an action that started a run spent.
	seen step.GitRef
	// using is the glob `using workflow` names; nil when there is none.
	using *step.Glob
}

// NewRuns returns the Runs of one scenario of an engine that Git events never start,
// recording runs through recorder.
func NewRuns[ID comparable](recorder RunRecorder[ID], shared service.EngineState, cfg RunsConfig) *Runs[ID, NoSearch] {
	return &Runs[ID, NoSearch]{cfg: cfg, recorder: recorder, shared: shared}
}

// NewRunsWithFinder returns the Runs of one scenario of a Git engine, recording runs
// and finding the ones Git events caused through finder.
func NewRunsWithFinder[ID comparable, T any](finder RunFinder[ID, T], shared service.EngineState, cfg RunsConfig) *Runs[ID, T] {
	return &Runs[ID, T]{cfg: cfg, recorder: finder, finder: finder, shared: shared}
}

// UsingWorkflow implements `Given using workflow "{glob}"`: the glob selects the
// workflow among the runs an action caused, and what a start starts. An empty glob
// selects none, so every run matches.
func (r *Runs[ID, T]) UsingWorkflow(ctx context.Context, workflow step.Glob) (context.Context, error) {
	r.using = nil
	if workflow.String() != "" {
		r.using = &workflow
	}
	return ctx, nil
}

// selects reports whether a run of the workflow named name is the workflow the
// scenario uses.
func (r *Runs[ID, T]) selects(name string) bool {
	return r.using == nil || r.using.Match(name)
}

// usingText is the glob `using workflow` names, as written; empty when there is none.
func (r *Runs[ID, T]) usingText() string {
	if r.using == nil {
		return ""
	}
	return r.using.String()
}

// Started makes id, a run of the workflow name at url that an action returned, the run
// the expectations refer to, and spends the Git event before it. The run is recorded,
// and becomes the scenario's workflow, even when it is not of the workflow the scenario
// uses, which fails the action.
func (r *Runs[ID, T]) Started(id ID, name, url string) error {
	r.spend()
	r.run, r.known, r.search = id, true, nil
	r.recorder.Record(id)
	if err := r.workflow(id, url); err != nil {
		return err
	}
	if !r.selects(name) {
		return fmt.Errorf("%s: %w: run %v is of %q, not %q", r.cfg.Prefix, errOtherWorkflow, id, name, r.usingText())
	}
	return nil
}

// Expect makes the run t finds the one the expectations refer to, for an action that
// did not return it, and spends the Git event before it. Only a RunFinder can find it.
func (r *Runs[ID, T]) Expect(t T) {
	r.spend()
	var zero ID
	r.run, r.known, r.search = zero, false, &t
}

// Require fails at once when no run can ever be found: the recorder cannot find any,
// or no action created or caused one.
func (r *Runs[ID, T]) Require() error {
	r.follow()
	if err := r.recorder.Require(); err != nil {
		return err //nolint:wrapcheck // the recorder's own error, already prefixed
	}
	if !r.known && r.search == nil {
		return fmt.Errorf("%s: %w", r.cfg.Prefix, ErrNoWorkflow)
	}
	return nil
}

// Current returns the run the expectations refer to, looking once for the one the
// last action caused if it is not known yet. It returns ErrNotYet while that run has
// not appeared.
func (r *Runs[ID, T]) Current(ctx context.Context) (ID, error) {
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
	runs, err := r.finder.Find(ctx, *r.search)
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
		r.run, r.known, r.search = found[0], true, nil
		r.recorder.Record(found[0])
		return found[0], r.workflow(found[0], runs[matching[0]].URL)
	default:
		return zero, fmt.Errorf("%s: %w: runs %v", r.cfg.Prefix, ErrAmbiguousWorkflow, found)
	}
}

// One returns the index of the one name that is the workflow the scenario uses, among
// what a start could start: workflow files, templates. It fails with
// ErrNoWorkflowMatches when there is none, and ErrAmbiguousWorkflow when there are
// several: Sauron never picks one.
func (r *Runs[ID, T]) One(names []string) (int, error) {
	found := r.matching(names)
	switch len(found) {
	case 0:
		return 0, fmt.Errorf("%s: %w: %q", r.cfg.Prefix, ErrNoWorkflowMatches, r.usingText())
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
func (r *Runs[ID, T]) matching(names []string) []int {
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
func (r *Runs[ID, T]) Known() (ID, bool) {
	return r.run, r.known
}

// workflow records the run id, at url, as the scenario's workflow.
func (r *Runs[ID, T]) workflow(id ID, url string) error {
	if err := r.shared.WithWorkflow(step.Workflow{ID: fmt.Sprint(id), URL: url}); err != nil {
		return fmt.Errorf("%s: %w", r.cfg.Prefix, err)
	}
	return nil
}

// GitRef reads what the repository worked on from the scenario's State.
func (r *Runs[ID, T]) GitRef() step.GitRef {
	ref, _ := r.shared.GitRef()
	return ref
}

// follow makes the run the last Git event caused the one the expectations refer to,
// when the repository recorded an event the tracker has not followed yet. Without a
// RunFinder, Git events start no run.
func (r *Runs[ID, T]) follow() {
	if r.finder == nil {
		return
	}
	ref := r.GitRef()
	if ref.Event == step.EventNone || ref == r.seen {
		return
	}
	r.seen = ref
	t := r.finder.Search(ref)
	var zero ID
	r.run, r.known, r.search = zero, false, &t
}

// spend marks the Git event the repository recorded as followed.
func (r *Runs[ID, T]) spend() {
	r.seen = r.GitRef()
}
