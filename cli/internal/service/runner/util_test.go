package runner

import (
	"cmp"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"testing"

	"github.com/alitto/pond/v2"
	messages "github.com/cucumber/messages/go/v34"
	"github.com/oklog/ulid/v2"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.opentelemetry.io/otel/trace"
	"go.opentelemetry.io/otel/trace/noop"
	"go.uber.org/fx"

	"github.com/raitonbl/sauron/cli/internal/service"
	discoveryservice "github.com/raitonbl/sauron/cli/internal/service/discovery"
	"github.com/raitonbl/sauron/cli/pkg/event"
)

var (
	errBoom = errors.New("boom")
	errHook = errors.New("hook failed")
	errOpen = errors.New("permission denied")
)

// newTestPlan is a plan as the scheduler gives it: a fresh id and a bus of its own.
func newTestPlan(path, reportDir string) service.RunPlan {
	return service.RunPlan{ID: ulid.Make().String(), Path: path, ReportDirectory: reportDir, Events: event.New[service.Event]()}
}

// newRecordingPlan is newTestPlan on a recordingBus. Once Run has returned, the function gives the
// planned scenarios of its RunStartedEvent and the finished scenarios' results in the plan's order,
// then as written, each carrying its planned scenario found by Location (godog's own ids differ).
func newRecordingPlan(path, reportDir string) (service.RunPlan, func() ([]service.Scenario, []service.ScenarioResult)) {
	plan := newTestPlan(path, reportDir)
	events := recordOn(plan.Events)
	return plan, func() ([]service.Scenario, []service.ScenarioResult) {
		// A run closes its bus before it returns, but one refused before it began has not.
		plan.Events.Close()
		plan.Events.Wait()
		var (
			planned []service.Scenario
			results []service.ScenarioResult
		)
		for _, e := range events() {
			switch e := e.(type) {
			case service.RunStartedEvent:
				planned = e.Scenarios
			case service.ScenarioFinishedEvent:
				results = append(results, e.Result)
			}
		}
		order := make(map[string]int, len(planned))
		for i, p := range planned {
			order[p.Pickle.Location()] = i
		}
		for i, r := range results {
			if j, ok := order[r.Scenario.Location()]; ok {
				results[i].Scenario = planned[j].Pickle
			}
		}
		slices.SortStableFunc(results, func(a, b service.ScenarioResult) int {
			return cmp.Or(cmp.Compare(order[a.Scenario.Location()], order[b.Scenario.Location()]), writtenOrder(a, b))
		})
		return planned, results
	}
}

// writtenOrder sorts results by feature file, then in the order written: by line, then by AST ids.
func writtenOrder(a, b service.ScenarioResult) int {
	return cmp.Or(
		strings.Compare(a.Scenario.Source.Path, b.Scenario.Source.Path),
		cmp.Compare(a.Scenario.Line(), b.Scenario.Line()),
		strings.Compare(strings.Join(a.Scenario.AstNodeIds, ","), strings.Join(b.Scenario.AstNodeIds, ",")),
	)
}

var noopTracer = noop.NewTracerProvider().Tracer("")

// realDiscovery is service/discovery's service and parser, built from its fx options.
func realDiscovery() (service.DiscoveryService, service.FeatureParser) {
	var (
		discovery service.DiscoveryService
		parser    service.FeatureParser
	)
	app := fx.New(
		fx.NopLogger,
		fx.Supply(fx.Annotate(noopTracer, fx.As(new(trace.Tracer)))),
		discoveryservice.NewFxOption(),
		fx.Populate(&discovery, &parser),
	)
	if err := app.Err(); err != nil {
		panic(err)
	}
	return discovery, parser
}

// writeFiles writes files, by slash-separated path, under a new temporary directory and
// returns it.
func writeFiles(t testing.TB, files map[string]string) string {
	t.Helper()
	dir := t.TempDir()
	for name, content := range files {
		path := filepath.Join(dir, filepath.FromSlash(name))
		require.NoError(t, os.MkdirAll(filepath.Dir(path), 0o755))
		require.NoError(t, os.WriteFile(path, []byte(content), 0o600))
	}
	return dir
}

// newFeature parses content as the feature file at path.
func newFeature(t testing.TB, path, content string) service.FeatureFile {
	t.Helper()
	dir := writeFiles(t, map[string]string{path: content})
	_, parser := realDiscovery()
	feature, err := parser.Parse(t.Context(), service.Source{Path: filepath.Join(dir, path)})
	require.NoError(t, err)
	return feature
}

// lock leaves dir/locked holding a file it cannot lose, so removing dir fails, and returns
// the folder to unlock.
func lock(dir string) (string, error) {
	locked := filepath.Join(dir, "locked")
	if err := os.Mkdir(locked, 0o700); err != nil {
		return "", err
	}
	if err := os.WriteFile(filepath.Join(locked, "f"), nil, 0o600); err != nil {
		return "", err
	}
	return locked, os.Chmod(locked, 0o500)
}

// requireLockable skips the test where lock does not stop a removal (as root, or on a
// filesystem that ignores modes).
func requireLockable(t *testing.T) {
	t.Helper()
	dir := t.TempDir()
	locked, err := lock(dir)
	require.NoError(t, err)
	if os.RemoveAll(dir) == nil {
		t.Skip("a folder's mode does not stop a removal here")
	}
	require.NoError(t, os.Chmod(locked, 0o700))
}

// recordEvents is a publish that keeps every event it is given, from any goroutine, and a
// function giving the events kept so far.
func recordEvents() (publish func(service.Event), events func() []service.Event) {
	var (
		mu   sync.Mutex
		kept []service.Event
	)
	publish = func(e service.Event) {
		mu.Lock()
		defer mu.Unlock()
		kept = append(kept, e)
	}
	return publish, func() []service.Event {
		mu.Lock()
		defer mu.Unlock()
		return slices.Clone(kept)
	}
}

// newAppPondPool is the app pool as the graph builds it: unbounded, with no panic recovery. It is
// built inside a bubble for a bubble test and never stopped.
func newAppPondPool() pond.Pool {
	return pond.NewPool(0, pond.WithoutPanicRecovery())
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

// tracking hands every task to submit and counts the tasks it accepted that have not returned.
func tracking(submit func(func()) error) (func(func()) error, func() int32) {
	var running atomic.Int32
	return func(task func()) error {
		running.Add(1)
		err := submit(func() {
			defer running.Add(-1)
			task()
		})
		if err != nil {
			running.Add(-1)
		}
		return err
	}, running.Load
}

// recordingBus is a bus with a subscriber that keeps every event, and a function giving the
// events kept so far: every one of them once the bus has been closed and waited for.
func recordingBus() (*event.Bus[service.Event], func() []service.Event) {
	bus := event.New[service.Event]()
	return bus, recordOn(bus)
}

// recordOn attaches to bus a subscriber that keeps every event, and gives the events kept so far.
func recordOn(bus *event.Bus[service.Event]) func() []service.Event {
	record, events := recordEvents()
	attachTo(bus, record)
	return events
}

// attachTo attaches to bus a subscriber that gives each event to consume.
func attachTo(bus *event.Bus[service.Event], consume func(service.Event)) {
	_, err := bus.Attach(newAppPondPool().Go, func(events <-chan event.Envelope[service.Event]) {
		for env := range events {
			consume(env.Event)
		}
	})
	if err != nil {
		panic(err)
	}
}

// resultsOf keeps the results of events' ScenarioFinishedEvent, in the order written.
func resultsOf(events []service.Event) []service.ScenarioResult {
	var results []service.ScenarioResult
	for _, e := range events {
		if finished, ok := e.(service.ScenarioFinishedEvent); ok {
			results = append(results, finished.Result)
		}
	}
	slices.SortStableFunc(results, writtenOrder)
	return results
}

// traceIDsOf keeps the trace ids of events' ScenarioStartedEvent, in the order sent.
func traceIDsOf(events []service.Event) []string {
	var ids []string
	for _, e := range events {
		if started, ok := e.(service.ScenarioStartedEvent); ok {
			ids = append(ids, started.TraceID)
		}
	}
	return ids
}

// wantFeature is a feature file's result: its source, under the test's folder, and its
// scenarios' names and outcomes, in order.
type wantFeature struct {
	source    service.Source
	scenarios []string
	outcomes  []service.Outcome
}

func featuresOf(dir string, results []service.ScenarioResult) []wantFeature {
	features := byFeature(results)
	got := make([]wantFeature, 0, len(features))
	for _, feature := range features {
		source := feature[0].Scenario.Source
		source.Path, _ = filepath.Rel(dir, source.Path)
		source.Path = filepath.ToSlash(source.Path)
		f := wantFeature{source: source}
		for _, s := range feature {
			f.scenarios = append(f.scenarios, s.Scenario.Name)
			f.outcomes = append(f.outcomes, s.Outcome)
		}
		got = append(got, f)
	}
	return got
}

// byFeature splits results into runs of one feature file each: a file whose results are not
// together comes twice.
func byFeature(results []service.ScenarioResult) [][]service.ScenarioResult {
	var features [][]service.ScenarioResult
	for i, s := range results {
		if i == 0 || s.Scenario.Source != results[i-1].Scenario.Source {
			features = append(features, nil)
		}
		features[len(features)-1] = append(features[len(features)-1], s)
	}
	return features
}

// plannedScenariosOf is plannedOf's scenarios.
func plannedScenariosOf(features []service.FeatureFile) []service.Scenario {
	_, planned := plannedOf(features)
	return planned
}

// suiteOf is a suite of features that keeps no event, without a timeout, that runs one
// scenario at a time, admitted for the test.
func suiteOf(t testing.TB, features ...service.FeatureFile) suite {
	t.Helper()
	return suiteOn(t, func(service.Event) {}, features...)
}

// suiteOn is suiteOf's suite, publishing to publish.
func suiteOn(t testing.TB, publish func(service.Event), features ...service.FeatureFile) suite {
	t.Helper()
	return suite{
		Features: features, Root: t.TempDir(), Concurrency: 1, Slots: pond.NewPool(4), Admission: t.Context(),
		Publish: publish, FeaturePublisher: newFeatureEventPublisher(publish, plannedScenariosOf(features)),
	}
}

// withoutGroupsAndFeatures is events without the group and feature events, for the tests
// that compare a whole list of a scenario's events.
func withoutGroupsAndFeatures(events []service.Event) []service.Event {
	return slices.DeleteFunc(slices.Clone(events), func(e service.Event) bool {
		switch e.(type) {
		case service.GroupStartedEvent, service.GroupFinishedEvent, service.FeatureStartedEvent, service.FeatureFinishedEvent:
			return true
		default:
			return false
		}
	})
}

func TestNewRecordingPlan(t *testing.T) {
	a := newFeature(t, "a.feature", "Feature: a\n  Scenario: one\n    Given a\n  Scenario: two\n    Given b\n")
	b := newFeature(t, "b.feature", "Feature: b\n  Scenario: three\n    Given c\n")
	planned := plannedScenariosOf([]service.FeatureFile{a, b})
	scenario := func(f service.FeatureFile, i int) service.Pickle {
		return service.Pickle{Source: f.Source, Pickle: f.Pickles[i]}
	}
	reparsed := func(line int64) service.Pickle {
		pickle := *a.Pickles[0]
		pickle.Id = "1"
		pickle.Location = &messages.Location{Line: line}
		return service.Pickle{Source: a.Source, Pickle: &pickle}
	}
	finished := func(s service.Pickle) service.Event {
		return service.ScenarioFinishedEvent{Result: service.ScenarioResult{Scenario: s, Outcome: service.OutcomePassed}}
	}
	tests := []struct {
		name   string
		events []service.Event
		want   []service.Pickle
	}{
		{
			name:   "in the plan's order, whatever the order finished",
			events: []service.Event{finished(scenario(b, 0)), service.RunFinishedEvent{}, finished(scenario(a, 1)), finished(scenario(a, 0))},
			want:   []service.Pickle{scenario(a, 0), scenario(a, 1), scenario(b, 0)},
		},
		{
			name:   "a re-parsed scenario carries the planned one",
			events: []service.Event{finished(reparsed(a.Pickles[0].Location.Line))},
			want:   []service.Pickle{scenario(a, 0)},
		},
		{
			name:   "a scenario that is not planned keeps its own",
			events: []service.Event{finished(reparsed(99))},
			want:   []service.Pickle{reparsed(99)},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Arrange
			plan, recorded := newRecordingPlan("", "")

			// Act
			plan.Events.Publish(service.RunStartedEvent{Scenarios: planned})
			for _, e := range tt.events {
				plan.Events.Publish(e)
			}
			gotPlanned, got := recorded()

			// Assert
			assert.Equal(t, planned, gotPlanned)
			scenarios := make([]service.Pickle, 0, len(got))
			for _, r := range got {
				scenarios = append(scenarios, r.Scenario)
			}
			assert.Equal(t, tt.want, scenarios)
		})
	}
}
