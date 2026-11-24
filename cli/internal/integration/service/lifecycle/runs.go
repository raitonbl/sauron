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
	ErrNoWorkflow        = errors.New("no workflow: no action has created or caused one yet")
	ErrAmbiguousWorkflow = errors.New("more than one workflow matches: name one with `using workflow`")
	ErrNoWorkflowMatches = errors.New("no workflow matches")
	errOtherWorkflow     = errors.New("the started run is not of the workflow the scenario uses")
	// A watch keeps waiting on errNotYet.
	errNotYet = watch.NotYet("no workflow found yet")
)

type RunCandidate[ID comparable] struct {
	ID   ID
	Name string
	URL  string
}

// The errors of a RunRecorder carry the provider's prefix.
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
	Search(ref step.GitRef) T
	Find(ctx context.Context, t T) ([]RunCandidate[ID], error)
}

type NoSearch struct{}

type Runs[ID comparable, T any] struct {
	prefix   string
	recorder RunRecorder[ID]
	// finder is the recorder of a Runs NewRunsWithFinder returns; nil when Git events
	// start no run.
	finder RunFinder[ID, T]
	shared service.EngineState
	run    ID
	known  bool
	// search says how to find the run the last action caused, while it has not been
	// found. Nil once found, or when the action returned its run.
	search *T
	// seen is the last Git ref followed, or the one an action that started a run spent.
	seen  step.GitRef
	using *step.Glob
}

func NewRuns[ID comparable](prefix string, recorder RunRecorder[ID], shared service.EngineState) *Runs[ID, NoSearch] {
	return &Runs[ID, NoSearch]{prefix: prefix, recorder: recorder, shared: shared}
}

func NewRunsWithFinder[ID comparable, T any](prefix string, finder RunFinder[ID, T], shared service.EngineState) *Runs[ID, T] {
	return &Runs[ID, T]{prefix: prefix, recorder: finder, finder: finder, shared: shared}
}

// An empty glob selects none, so every run matches.
func (r *Runs[ID, T]) UsingWorkflow(ctx context.Context, workflow step.Glob) (context.Context, error) {
	r.using = nil
	if workflow.String() != "" {
		r.using = &workflow
	}
	return ctx, nil
}

func (r *Runs[ID, T]) selects(name string) bool {
	return r.using == nil || r.using.Match(name)
}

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
	r.found(id)
	if err := r.workflow(id, url); err != nil {
		return err
	}
	if !r.selects(name) {
		return fmt.Errorf("%s: %w: run %v is of %q, not %q", r.prefix, errOtherWorkflow, id, name, r.usingText())
	}
	return nil
}

// Expect spends the Git event before the run; only a RunFinder can find it.
func (r *Runs[ID, T]) Expect(t T) {
	r.spend()
	r.searching(t)
}

// Require fails at once when no run can ever be found: the recorder cannot find any,
// or no action created or caused one.
func (r *Runs[ID, T]) Require() error {
	r.follow()
	if err := r.recorder.Require(); err != nil {
		return err
	}
	if !r.known && r.search == nil {
		return fmt.Errorf("%s: %w", r.prefix, ErrNoWorkflow)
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
		return zero, fmt.Errorf("%s: %w", r.prefix, ErrNoWorkflow)
	}
	runs, err := r.finder.Find(ctx, *r.search)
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
		r.found(found[0])
		return found[0], r.workflow(found[0], runs[matching[0]].URL)
	default:
		return zero, fmt.Errorf("%s: %w: runs %v", r.prefix, ErrAmbiguousWorkflow, found)
	}
}

// One fails with ErrNoWorkflowMatches when there is none, and ErrAmbiguousWorkflow when there are several.
func (r *Runs[ID, T]) One(names []string) (int, error) {
	found := r.matching(names)
	switch len(found) {
	case 0:
		return 0, fmt.Errorf("%s: %w: %q", r.prefix, ErrNoWorkflowMatches, r.usingText())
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

func (r *Runs[ID, T]) matching(names []string) []int {
	var found []int
	for i, n := range names {
		if r.selects(n) {
			found = append(found, i)
		}
	}
	return found
}

// Known is a test seam: the providers' tests read it, nothing else does.
func (r *Runs[ID, T]) Known() (ID, bool) {
	return r.run, r.known
}

func (r *Runs[ID, T]) workflow(id ID, url string) error {
	if err := r.shared.WithWorkflow(step.Workflow{ID: fmt.Sprint(id), URL: url}); err != nil {
		return fmt.Errorf("%s: %w", r.prefix, err)
	}
	return nil
}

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
	r.searching(r.finder.Search(ref))
}

func (r *Runs[ID, T]) found(id ID) {
	r.run, r.known, r.search = id, true, nil
	r.recorder.Record(id)
}

func (r *Runs[ID, T]) searching(t T) {
	var zero ID
	r.run, r.known, r.search = zero, false, &t
}

func (r *Runs[ID, T]) spend() {
	r.seen = r.GitRef()
}
