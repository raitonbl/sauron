package scheduler

import (
	"context"
	"errors"
	"path/filepath"
	"strconv"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/alitto/pond/v2"
	messages "github.com/cucumber/messages/go/v34"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"
	"go.uber.org/zap"

	"github.com/raitonbl/sauron/cli/internal/app/config"
	"github.com/raitonbl/sauron/cli/internal/execution/model"
	"github.com/raitonbl/sauron/cli/internal/execution/service"
	servicemock "github.com/raitonbl/sauron/cli/internal/execution/service/mock"
	"github.com/raitonbl/sauron/cli/internal/execution/service/store"
	"github.com/raitonbl/sauron/cli/pkg/event"
)

const (
	testExecutionID = "01JDZ8AAAAAAAAAAAAAAAAAAAA"
	testFeatureID   = "01JDZ8FFFFFFFFFFFFFFFFFFFF"
	testScenarioA   = "01JDZ8SAAAAAAAAAAAAAAAAAAA"
	testScenarioB   = "01JDZ8SBBBBBBBBBBBBBBBBBBB"
)

var (
	testNow = time.Date(2026, 11, 28, 10, 0, 0, 0, time.UTC)
	errBoom = errors.New("boom")
)

func atSecond(s int) time.Time {
	return testNow.Add(time.Duration(s) * time.Second)
}

func newTestScenario(id string, line int64) model.Scenario {
	src := model.FeatureSource{Path: "/home/dev/features/gitlab/merge_request.feature", Project: "gitlab"}
	pickle := &messages.Pickle{
		Id:       id,
		Name:     "scenario " + id,
		Location: &messages.Location{Line: line},
		Steps:    []*messages.PickleStep{{Text: "a commit is pushed"}, {Text: "the pipeline passes"}},
	}
	return model.Scenario{
		Pickle:       model.SourcedPickle{Source: src, Pickle: pickle},
		FeatureID:    testFeatureID,
		Group:        "gitlab",
		StepKeywords: []string{"When", "Then"},
		StepLines:    []int64{line + 1, line + 2},
		Directory:    "gitlab/merge_request/" + id,
	}
}

func runEvents() (model.RunStartedEvent, []model.SourcedPickle) {
	a, b := newTestScenario(testScenarioA, 3), newTestScenario(testScenarioB, 9)
	started := model.RunStartedEvent{
		RunID:     testExecutionID,
		Name:      "Release check",
		Path:      "/home/dev/features",
		At:        testNow,
		Features:  []model.Feature{{ID: testFeatureID, Name: "Merge request pipelines", Source: a.Pickle.Source}},
		Scenarios: []model.Scenario{a, b},
	}
	return started, []model.SourcedPickle{a.Pickle, b.Pickle}
}

func scenarioStarted(sc model.SourcedPickle, s int) model.ScenarioStartedEvent {
	return model.ScenarioStartedEvent{Scenario: sc, TraceID: "trace-" + sc.Id, At: atSecond(s)}
}

func scenarioFinished(sc model.SourcedPickle, outcome model.Outcome, err error, s int) model.ScenarioFinishedEvent {
	return model.ScenarioFinishedEvent{
		Result: model.ScenarioResult{Scenario: sc, Outcome: outcome, Err: err, Duration: time.Second},
		At:     atSecond(s),
	}
}

// lastAPIEventID is "id-" and the number of changes published.
func newTestExecution(t testing.TB) (*execution, *[]model.ExecutionChange) {
	t.Helper()
	changes := &[]model.ExecutionChange{}
	e := &execution{
		snapshot: model.ExecutionSnapshot{
			ID:                 testExecutionID,
			Name:               "Release check",
			Path:               "/home/dev/features",
			ReportDirectory:    "/home/dev/reports/release-check",
			Parameters:         map[string]string{"version": "1"},
			MaximumConcurrency: 1,
			State:              model.ExecutionStateStarting,
			CreationDate:       testNow,
		},
		cancel:         func() {},
		drain:          make(chan struct{}),
		done:           make(chan struct{}),
		publish:        func(c model.ExecutionChange) { *changes = append(*changes, c) },
		lastAPIEventID: func() string { return "id-" + strconv.Itoa(len(*changes)) },
		now:            func() time.Time { return testNow },
	}
	return e, changes
}

func kinds(changes []model.ExecutionChange) []model.ExecutionChangeKind {
	var out []model.ExecutionChangeKind
	for _, c := range changes {
		out = append(out, c.Kind)
	}
	return out
}

func closed(ch <-chan struct{}) bool {
	select {
	case <-ch:
		return true
	default:
		return false
	}
}

type recordedChange struct {
	Kind  model.ExecutionChangeKind
	ID    string
	State model.ExecutionState
}

type recorder struct {
	mu      sync.Mutex
	changes []recordedChange
}

func (r *recorder) encode(c model.ExecutionChange) model.APIEvent {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.changes = append(r.changes, recordedChange{Kind: c.Kind, ID: c.Execution.ID, State: c.Execution.State})
	return model.APIEvent{ExecutionID: c.Execution.ID, Type: strconv.Itoa(int(c.Kind))}
}

func (r *recorder) states(id string) []model.ExecutionState {
	r.mu.Lock()
	defer r.mu.Unlock()
	var out []model.ExecutionState
	for _, c := range r.changes {
		if c.ID == id && (c.Kind == model.ExecutionCreated || c.Kind == model.ExecutionStateChanged) {
			out = append(out, c.State)
		}
	}
	return out
}

func cancelledContext(t *testing.T) context.Context {
	t.Helper()
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	return ctx
}

// The scheduler is stopped, without waiting for its executions, when the test ends; its pool is
// built where it is called, so inside a bubble for a bubble test, and never stopped.
func newTestScheduler(t *testing.T, runner service.Runner) (*scheduler, *recorder) {
	t.Helper()
	rec := &recorder{}
	s := newScheduler(schedulerParams{
		Runner:      runner,
		Encode:      rec.encode,
		Cfg:         config.Configuration{EnvPrefix: "SAURON"},
		AppPondPool: pond.NewPool(0, pond.WithoutPanicRecovery()),
		Logger:      zap.NewNop(),
	})
	t.Cleanup(func() { _ = s.Stop(cancelledContext(t)) })
	return s, rec
}

// As newTestScheduler, keeping its executions in a store over dir.
func newTestStoreScheduler(t *testing.T, runner service.Runner, cache config.ExecutionCache, dir string) (*scheduler, *recorder) {
	t.Helper()
	rec := &recorder{}
	s := newScheduler(schedulerParams{
		Runner:      runner,
		Encode:      rec.encode,
		Cfg:         config.Configuration{EnvPrefix: "SAURON", Web: config.Web{ExecutionCache: cache}},
		AppPondPool: pond.NewPool(0, pond.WithoutPanicRecovery()),
		Logger:      zap.NewNop(),
		Store:       store.New(dir),
	})
	t.Cleanup(func() { _ = s.Stop(cancelledContext(t)) })
	return s, rec
}

func newMockBasedRunner(run func(ctx context.Context, plan service.RunPlan) error) *servicemock.MockBasedRunner {
	runner := &servicemock.MockBasedRunner{}
	runner.On("Run", mock.Anything, mock.Anything).Return(run)
	return runner
}

func refusingAfter(n int, submit func(func()) error) func(func()) error {
	var accepted atomic.Int32
	return func(task func()) error {
		if accepted.Add(1) > int32(n) {
			return pond.ErrPoolStopped
		}
		return submit(task)
	}
}

func blockingRunner(calls *atomic.Int32) service.Runner {
	return newMockBasedRunner(func(ctx context.Context, plan service.RunPlan) error {
		calls.Add(1)
		<-ctx.Done()
		plan.Events.Close()
		return ctx.Err()
	})
}

func replayingRunner(err error, events ...model.Event) service.Runner {
	return newMockBasedRunner(func(_ context.Context, plan service.RunPlan) error {
		for _, ev := range events {
			plan.Events.Publish(ev)
		}
		plan.Events.Close()
		return err
	})
}

// Never closes the plan's bus.
func refusingRunner(err error) service.Runner {
	return newMockBasedRunner(func(context.Context, service.RunPlan) error {
		return err
	})
}

func spec(t *testing.T, name string) service.ExecutionSpec {
	t.Helper()
	root := t.TempDir()
	return service.ExecutionSpec{
		Name:               name,
		Path:               filepath.Join(root, "features"),
		ReportDirectory:    filepath.Join(root, "report"),
		MaximumConcurrency: 1,
	}
}

func (r *recorder) last() recordedChange {
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.changes[len(r.changes)-1]
}

// Its runner publishes its events, waits for its context to end, closes cancelled and returns once release is called.
type heldRun struct {
	cancelled chan struct{}
	release   func()
	runner    service.Runner
}

func newHeldRun(t *testing.T, events ...model.Event) *heldRun {
	t.Helper()
	cancelled, released := make(chan struct{}), make(chan struct{})
	run := &heldRun{cancelled: cancelled, release: sync.OnceFunc(func() { close(released) })}
	run.runner = newMockBasedRunner(func(ctx context.Context, plan service.RunPlan) error {
		for _, ev := range events {
			plan.Events.Publish(ev)
		}
		<-ctx.Done()
		close(cancelled)
		<-released
		plan.Events.Close()
		return ctx.Err()
	})
	t.Cleanup(run.release)
	return run
}

func drainingRunner(drains chan<- (<-chan struct{})) service.Runner {
	return newMockBasedRunner(func(ctx context.Context, plan service.RunPlan) error {
		drains <- plan.Drain
		select {
		case <-plan.Drain:
		case <-ctx.Done():
		}
		plan.Events.Close()
		return nil
	})
}

func schedule(t *testing.T, s *scheduler, name string) model.ExecutionSnapshot {
	t.Helper()
	got, err := s.Schedule(t.Context(), spec(t, name))
	require.NoError(t, err)
	return got
}

func requireState(t *testing.T, s *scheduler, id string, want model.ExecutionState) {
	t.Helper()
	require.Eventually(t, func() bool {
		got, err := s.Get(id)
		return err == nil && got.State == want
	}, time.Second, time.Millisecond)
}

// Publishes 1 000 activity changes of scenario a without yielding once the run started, then runs until its context ends.
func floodingRunner(publishing chan<- struct{}) service.Runner {
	started, sc := runEvents()
	return newMockBasedRunner(func(ctx context.Context, plan service.RunPlan) error {
		plan.Events.Publish(started)
		close(publishing)
		for range 1000 {
			plan.Events.Publish(model.ScenarioEngineActivityChangedEvent{
				Scenario: sc[0],
				Activity: model.EngineActivity{GitEvent: "push"},
				At:       atSecond(1),
			})
		}
		<-ctx.Done()
		plan.Events.Close()
		return ctx.Err()
	})
}

// Without waiting; open is false once the subscription's channel is closed.
func received(sub *event.Subscription[model.APIEvent]) (envelopes []event.Envelope[model.APIEvent], open bool) {
	for {
		select {
		case env, ok := <-sub.C():
			if !ok {
				return envelopes, false
			}
			envelopes = append(envelopes, env)
		default:
			return envelopes, true
		}
	}
}

func lastIDOf(envelopes []event.Envelope[model.APIEvent]) string {
	if len(envelopes) == 0 {
		return ""
	}
	return envelopes[len(envelopes)-1].ID
}

type seenEnvelope struct {
	ID          string
	Reset       bool
	ExecutionID string
	Kind        string
}

func seen(envelopes []event.Envelope[model.APIEvent]) []seenEnvelope {
	var out []seenEnvelope
	for _, env := range envelopes {
		out = append(out, seenEnvelope{ID: env.ID, Reset: env.Reset, ExecutionID: env.Event.ExecutionID, Kind: env.Event.Type})
	}
	return out
}

func kindNames(kinds ...model.ExecutionChangeKind) []string {
	var out []string
	for _, k := range kinds {
		out = append(out, strconv.Itoa(int(k)))
	}
	return out
}

func eventKinds(envelopes []event.Envelope[model.APIEvent]) []string {
	var out []string
	for _, env := range envelopes {
		out = append(out, env.Event.Type)
	}
	return out
}

func stateOf(t *testing.T, s *scheduler, id string) model.ExecutionState {
	t.Helper()
	got, err := s.Get(id)
	require.NoError(t, err)
	return got.State
}
