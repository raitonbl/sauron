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
	"github.com/stretchr/testify/require"

	"github.com/raitonbl/sauron/cli/internal/app/config"
	"github.com/raitonbl/sauron/cli/internal/service"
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

func testPlannedScenario(id string, line int64) service.PlannedScenario {
	src := service.Source{Path: "/home/dev/features/gitlab/merge_request.feature", Collection: "gitlab"}
	pickle := &messages.Pickle{
		Id:       id,
		Name:     "scenario " + id,
		Location: &messages.Location{Line: line},
		Steps:    []*messages.PickleStep{{Text: "a commit is pushed"}, {Text: "the pipeline passes"}},
	}
	return service.PlannedScenario{
		Scenario:  service.Scenario{Source: src, Pickle: pickle},
		FeatureID: testFeatureID,
		Group:     "gitlab",
		Keywords:  []string{"When", "Then"},
		Lines:     []int64{line + 1, line + 2},
		Directory: "gitlab/merge_request/" + id,
	}
}

// runEvents is one feature of two scenarios, a and b, of two steps each.
func runEvents() (service.RunStartedEvent, []service.Scenario) {
	a, b := testPlannedScenario(testScenarioA, 3), testPlannedScenario(testScenarioB, 9)
	started := service.RunStartedEvent{
		RunID:     testExecutionID,
		Name:      "Release check",
		Path:      "/home/dev/features",
		At:        testNow,
		Features:  []service.PlannedFeature{{ID: testFeatureID, Name: "Merge request pipelines", Source: a.Scenario.Source}},
		Scenarios: []service.PlannedScenario{a, b},
	}
	return started, []service.Scenario{a.Scenario, b.Scenario}
}

func scenarioStarted(sc service.Scenario, s int) service.ScenarioStartedEvent {
	return service.ScenarioStartedEvent{Scenario: sc, TraceID: "trace-" + sc.Id, At: atSecond(s)}
}

func scenarioFinished(sc service.Scenario, outcome service.Outcome, err error, s int) service.ScenarioFinishedEvent {
	return service.ScenarioFinishedEvent{
		Result: service.ScenarioResult{Scenario: sc, Outcome: outcome, Err: err, Duration: time.Second},
		At:     atSecond(s),
	}
}

// newTestExecution's recorder holds every change published; lastID is "id-" and how many there are.
func newTestExecution(t *testing.T) (*execution, *[]service.ExecutionChange) {
	t.Helper()
	changes := &[]service.ExecutionChange{}
	e := &execution{
		snapshot: service.ExecutionSnapshot{
			ID:                 testExecutionID,
			Name:               "Release check",
			Path:               "/home/dev/features",
			ReportDirectory:    "/home/dev/reports/release-check",
			Parameters:         map[string]string{"version": "1"},
			MaximumConcurrency: 1,
			State:              service.StateStarting,
			CreationDate:       testNow,
		},
		cancel:  func() {},
		drain:   make(chan struct{}),
		done:    make(chan struct{}),
		publish: func(c service.ExecutionChange) { *changes = append(*changes, c) },
		lastID:  func() string { return "id-" + strconv.Itoa(len(*changes)) },
		now:     func() time.Time { return testNow },
	}
	return e, changes
}

func kinds(changes []service.ExecutionChange) []service.ExecutionChangeKind {
	var out []service.ExecutionChangeKind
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
	Kind  service.ExecutionChangeKind
	ID    string
	State service.State
}

type recorder struct {
	mu      sync.Mutex
	changes []recordedChange
}

func (r *recorder) encode(c service.ExecutionChange) service.APIEvent {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.changes = append(r.changes, recordedChange{Kind: c.Kind, ID: c.Execution.ID, State: c.Execution.State})
	return service.APIEvent{ExecutionID: c.Execution.ID, Type: strconv.Itoa(int(c.Kind))}
}

// states are the states the execution was created with and changed to, in order.
func (r *recorder) states(id string) []service.State {
	r.mu.Lock()
	defer r.mu.Unlock()
	var out []service.State
	for _, c := range r.changes {
		if c.ID == id && (c.Kind == service.ExecutionCreated || c.Kind == service.ExecutionStateChanged) {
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

// newTestScheduler's scheduler is stopped, without waiting for its executions, when the test ends; its
// pool is built where it is called, so inside a bubble for a bubble test, and never stopped.
func newTestScheduler(t *testing.T, factory service.RunnerFactory) (*scheduler, *recorder) {
	t.Helper()
	rec := &recorder{}
	return newTestSchedulerEncoding(t, factory, rec.encode), rec
}

func newTestSchedulerEncoding(t *testing.T, factory service.RunnerFactory, encode service.EventEncoder) *scheduler {
	t.Helper()
	s, ok := newScheduler(params{
		Cfg:     config.Configuration{},
		Factory: factory,
		Encode:  encode,
		Global:  pond.NewPool(0, pond.WithoutPanicRecovery()),
	}).(*scheduler)
	if !ok {
		t.Fatal("newScheduler did not return a *scheduler")
	}
	t.Cleanup(func() { _ = s.Stop(cancelledContext(t)) })
	return s
}

// refusingAfter hands the first n tasks to submit, then refuses every later one as a stopped pool does.
func refusingAfter(n int, submit func(func()) error) func(func()) error {
	var accepted atomic.Int32
	return func(task func()) error {
		if accepted.Add(1) > int32(n) {
			return pond.ErrPoolStopped
		}
		return submit(task)
	}
}

// blocking runs until its context ends.
func blocking(calls *atomic.Int32) service.RunnerFactory {
	return func(ctx context.Context, _ config.Configuration, plan service.ExecutionPlan) (*service.ExecutionResult, error) {
		calls.Add(1)
		<-ctx.Done()
		plan.Events.Close()
		return nil, ctx.Err()
	}
}

func replaying(result *service.ExecutionResult, err error, events ...service.Event) service.RunnerFactory {
	return func(_ context.Context, _ config.Configuration, plan service.ExecutionPlan) (*service.ExecutionResult, error) {
		for _, ev := range events {
			plan.Events.Publish(ev)
		}
		plan.Events.Close()
		return result, err
	}
}

// refusing returns at once and never closes the plan's bus.
func refusing(err error) service.RunnerFactory {
	return func(context.Context, config.Configuration, service.ExecutionPlan) (*service.ExecutionResult, error) {
		return nil, err
	}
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

// heldRun's factory publishes its events, waits for its context to end, closes cancelled and
// returns once release is called.
type heldRun struct {
	cancelled chan struct{}
	release   func()
	factory   service.RunnerFactory
}

func newHeldRun(t *testing.T, events ...service.Event) *heldRun {
	t.Helper()
	cancelled, released := make(chan struct{}), make(chan struct{})
	run := &heldRun{cancelled: cancelled, release: sync.OnceFunc(func() { close(released) })}
	run.factory = func(ctx context.Context, _ config.Configuration, plan service.ExecutionPlan) (*service.ExecutionResult, error) {
		for _, ev := range events {
			plan.Events.Publish(ev)
		}
		<-ctx.Done()
		close(cancelled)
		<-released
		plan.Events.Close()
		return nil, ctx.Err()
	}
	t.Cleanup(run.release)
	return run
}

// draining hands over the plan's Drain channel and runs until it closes or its context ends.
func draining(drains chan<- (<-chan struct{})) service.RunnerFactory {
	return func(ctx context.Context, _ config.Configuration, plan service.ExecutionPlan) (*service.ExecutionResult, error) {
		drains <- plan.Drain
		select {
		case <-plan.Drain:
		case <-ctx.Done():
		}
		plan.Events.Close()
		return nil, nil
	}
}

func schedule(t *testing.T, s *scheduler, name string) service.ExecutionSnapshot {
	t.Helper()
	got, err := s.Schedule(t.Context(), spec(t, name))
	require.NoError(t, err)
	return got
}

func requireState(t *testing.T, s *scheduler, id string, want service.State) {
	t.Helper()
	require.Eventually(t, func() bool {
		got, err := s.Get(id)
		return err == nil && got.State == want
	}, time.Second, time.Millisecond)
}

// flooding closes publishing once the run started, publishes 1 000 activity changes of scenario a
// without yielding and then runs until its context ends.
func flooding(publishing chan<- struct{}) service.RunnerFactory {
	started, sc := runEvents()
	return func(ctx context.Context, _ config.Configuration, plan service.ExecutionPlan) (*service.ExecutionResult, error) {
		plan.Events.Publish(started)
		close(publishing)
		for range 1000 {
			plan.Events.Publish(service.ScenarioEngineActivityChangedEvent{
				Scenario: sc[0],
				Activity: service.EngineActivity{GitEvent: "push"},
				At:       atSecond(1),
			})
		}
		<-ctx.Done()
		plan.Events.Close()
		return nil, ctx.Err()
	}
}

// received is what the subscription holds now, without waiting; open is false once its channel
// is closed.
func received(sub *event.Subscription[service.APIEvent]) (envelopes []event.Envelope[service.APIEvent], open bool) {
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

func lastIDOf(envelopes []event.Envelope[service.APIEvent]) string {
	if len(envelopes) == 0 {
		return ""
	}
	return envelopes[len(envelopes)-1].ID
}

// seenEnvelope is an envelope without its time.
type seenEnvelope struct {
	ID          string
	Reset       bool
	ExecutionID string
	Kind        string
}

func seen(envelopes []event.Envelope[service.APIEvent]) []seenEnvelope {
	var out []seenEnvelope
	for _, env := range envelopes {
		out = append(out, seenEnvelope{ID: env.ID, Reset: env.Reset, ExecutionID: env.Event.ExecutionID, Kind: env.Event.Type})
	}
	return out
}

func kindNames(kinds ...service.ExecutionChangeKind) []string {
	var out []string
	for _, k := range kinds {
		out = append(out, strconv.Itoa(int(k)))
	}
	return out
}

func eventKinds(envelopes []event.Envelope[service.APIEvent]) []string {
	var out []string
	for _, env := range envelopes {
		out = append(out, env.Event.Type)
	}
	return out
}

func stateOf(t *testing.T, s *scheduler, id string) service.State {
	t.Helper()
	got, err := s.Get(id)
	require.NoError(t, err)
	return got.State
}
