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

	"github.com/raitonbl/sauron/cli/internal/execution/model"
	"github.com/raitonbl/sauron/cli/internal/execution/service"
	discoveryservice "github.com/raitonbl/sauron/cli/internal/execution/service/discovery"
	"github.com/raitonbl/sauron/cli/pkg/event"
)

var (
	errBoom = errors.New("boom")
	errHook = errors.New("hook failed")
	errOpen = errors.New("permission denied")
)

func newTestPlan(t testing.TB, path, reportDir string) service.RunPlan {
	t.Helper()
	return withSource(t, service.RunPlan{ID: ulid.Make().String(), Path: path, ReportDirectory: reportDir, Events: event.New[model.Event]()})
}

// Reads plan.Path as the command line opens it: a folder is a project of its name; a .feature file is the only
// selected file of its folder, with no project name. A path that does not exist gets a source with no root, for a
// mocked discovery.
func withSource(t testing.TB, plan service.RunPlan) service.RunPlan {
	t.Helper()
	p := model.Project{Name: filepath.Base(plan.Path), Path: plan.Path}
	info, err := os.Stat(plan.Path)
	if err != nil {
		plan.Source = service.NewProjectSource(p, nil, nil)
		return plan
	}
	if !info.IsDir() {
		p = model.Project{Path: filepath.Dir(plan.Path)}
		plan.Selection = model.Selection{filepath.Base(plan.Path): nil}
	}
	root, err := os.OpenRoot(p.Path)
	require.NoError(t, err)
	plan.Source = service.NewProjectSource(p, root, nil)
	t.Cleanup(func() { _ = plan.Source.Close() })
	return plan
}

// newTestPlan on a recordingBus. Once Run has returned, the function gives the planned scenarios and the finished ones'
// results in the plan's order, each carrying its planned scenario found by Location (godog's own ids differ).
func newRecordingPlan(t testing.TB, path, reportDir string) (service.RunPlan, func() ([]model.Scenario, []model.ScenarioResult)) {
	t.Helper()
	plan := newTestPlan(t, path, reportDir)
	events := recordOn(plan.Events)
	return plan, func() ([]model.Scenario, []model.ScenarioResult) {
		// A run closes its bus before it returns, but one refused before it began has not.
		plan.Events.Close()
		plan.Events.Wait()
		var (
			planned []model.Scenario
			results []model.ScenarioResult
		)
		for _, e := range events() {
			switch e := e.(type) {
			case model.RunStartedEvent:
				planned = e.Scenarios
			case model.ScenarioFinishedEvent:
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
		slices.SortStableFunc(results, func(a, b model.ScenarioResult) int {
			return cmp.Or(cmp.Compare(order[a.Scenario.Location()], order[b.Scenario.Location()]), writtenOrder(a, b))
		})
		return planned, results
	}
}

// Sorts results by feature file, then in the order written: by line, then by AST ids.
func writtenOrder(a, b model.ScenarioResult) int {
	return cmp.Or(
		strings.Compare(a.Scenario.Source.Path, b.Scenario.Source.Path),
		cmp.Compare(a.Scenario.Line(), b.Scenario.Line()),
		strings.Compare(strings.Join(a.Scenario.AstNodeIds, ","), strings.Join(b.Scenario.AstNodeIds, ",")),
	)
}

var noopTracer = noop.NewTracerProvider().Tracer("")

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

func newFeature(t testing.TB, path, content string) model.FeatureFile {
	t.Helper()
	dir := writeFiles(t, map[string]string{path: content})
	_, parser := realDiscovery()
	feature, err := parser.Parse(t.Context(), model.FeatureSource{Path: filepath.Join(dir, path)})
	require.NoError(t, err)
	return feature
}

// Returns the folder to unlock.
func makeUnremovable(dir string) (string, error) {
	locked := filepath.Join(dir, "locked")
	if err := os.Mkdir(locked, 0o700); err != nil {
		return "", err
	}
	if err := os.WriteFile(filepath.Join(locked, "f"), nil, 0o600); err != nil {
		return "", err
	}
	return locked, os.Chmod(locked, 0o500)
}

// Skips the test where a folder's mode does not stop a removal (as root, or on a filesystem that ignores modes).
func requireUnremovable(t *testing.T) {
	t.Helper()
	dir := t.TempDir()
	locked, err := makeUnremovable(dir)
	require.NoError(t, err)
	if os.RemoveAll(dir) == nil {
		t.Skip("a folder's mode does not stop a removal here")
	}
	require.NoError(t, os.Chmod(locked, 0o700))
}

// Safe from any goroutine.
func recordEvents() (publish func(model.Event), events func() []model.Event) {
	var (
		mu   sync.Mutex
		kept []model.Event
	)
	publish = func(e model.Event) {
		mu.Lock()
		defer mu.Unlock()
		kept = append(kept, e)
	}
	return publish, func() []model.Event {
		mu.Lock()
		defer mu.Unlock()
		return slices.Clone(kept)
	}
}

// As the graph builds it: unbounded, with no panic recovery; built inside the bubble of a bubble test and never stopped.
func newAppPondPool() pond.Pool {
	return pond.NewPool(0, pond.WithoutPanicRecovery())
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

// The count is of accepted tasks that have not returned.
func trackingSubmit(submit func(func()) error) (func(func()) error, func() int32) {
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

// The function gives the events kept so far: every one of them once the bus has been closed and waited for.
func recordingBus() (*event.Bus[model.Event], func() []model.Event) {
	bus := event.New[model.Event]()
	return bus, recordOn(bus)
}

func recordOn(bus *event.Bus[model.Event]) func() []model.Event {
	record, events := recordEvents()
	attachTo(bus, record)
	return events
}

func attachTo(bus *event.Bus[model.Event], consume func(model.Event)) {
	_, err := bus.Attach(newAppPondPool().Go, func(events <-chan event.Envelope[model.Event]) {
		for env := range events {
			consume(env.Event)
		}
	})
	if err != nil {
		panic(err)
	}
}

func resultsOf(events []model.Event) []model.ScenarioResult {
	var results []model.ScenarioResult
	for _, e := range events {
		if finished, ok := e.(model.ScenarioFinishedEvent); ok {
			results = append(results, finished.Result)
		}
	}
	slices.SortStableFunc(results, writtenOrder)
	return results
}

func traceIDsOf(events []model.Event) []string {
	var ids []string
	for _, e := range events {
		if started, ok := e.(model.ScenarioStartedEvent); ok {
			ids = append(ids, started.TraceID)
		}
	}
	return ids
}

type wantFeature struct {
	source    model.FeatureSource
	scenarios []string
	outcomes  []model.Outcome
}

func featuresOf(dir string, results []model.ScenarioResult) []wantFeature {
	features := byFeature(results)
	got := make([]wantFeature, 0, len(features))
	for _, feature := range features {
		source := feature[0].Scenario.Source
		source.Path, _ = filepath.Rel(dir, source.Path)
		source.Path = filepath.ToSlash(source.Path)
		// The root is the plan's; the path and the project say which file it is.
		source.Root = nil
		f := wantFeature{source: source}
		for _, s := range feature {
			f.scenarios = append(f.scenarios, s.Scenario.Name)
			f.outcomes = append(f.outcomes, s.Outcome)
		}
		got = append(got, f)
	}
	return got
}

// A file whose results are not together comes twice.
func byFeature(results []model.ScenarioResult) [][]model.ScenarioResult {
	var features [][]model.ScenarioResult
	for i, s := range results {
		if i == 0 || s.Scenario.Source != results[i-1].Scenario.Source {
			features = append(features, nil)
		}
		features[len(features)-1] = append(features[len(features)-1], s)
	}
	return features
}

func plannedScenariosOf(features []model.FeatureFile) []model.Scenario {
	_, planned := featuresAndScenariosOf(features)
	return planned
}

// Keeps no event, has no timeout, runs one scenario at a time and admits for the whole test.
func suiteOf(t testing.TB, features ...model.FeatureFile) suite {
	t.Helper()
	return suiteOn(t, func(model.Event) {}, features...)
}

func suiteOn(t testing.TB, publish func(model.Event), features ...model.FeatureFile) suite {
	t.Helper()
	return suite{
		Features: features, RunWorkDir: t.TempDir(), Concurrency: 1, Slots: pond.NewPool(4), Admission: t.Context(),
		Publish: publish, FeaturePublisher: newFeatureEventPublisher(publish, plannedScenariosOf(features)),
	}
}

func withoutGroupsAndFeatures(events []model.Event) []model.Event {
	return slices.DeleteFunc(slices.Clone(events), func(e model.Event) bool {
		switch e.(type) {
		case model.GroupStartedEvent, model.GroupFinishedEvent, model.FeatureStartedEvent, model.FeatureFinishedEvent:
			return true
		default:
			return false
		}
	})
}

func TestNewRecordingPlan(t *testing.T) {
	a := newFeature(t, "a.feature", "Feature: a\n  Scenario: one\n    Given a\n  Scenario: two\n    Given b\n")
	b := newFeature(t, "b.feature", "Feature: b\n  Scenario: three\n    Given c\n")
	planned := plannedScenariosOf([]model.FeatureFile{a, b})
	scenario := func(f model.FeatureFile, i int) model.SourcedPickle {
		return model.SourcedPickle{Source: f.Source, Pickle: f.Pickles[i]}
	}
	reparsed := func(line int64) model.SourcedPickle {
		pickle := *a.Pickles[0]
		pickle.Id = "1"
		pickle.Location = &messages.Location{Line: line}
		return model.SourcedPickle{Source: a.Source, Pickle: &pickle}
	}
	finished := func(s model.SourcedPickle) model.Event {
		return model.ScenarioFinishedEvent{Result: model.ScenarioResult{Scenario: s, Outcome: model.OutcomePassed}}
	}
	tests := []struct {
		name   string
		events []model.Event
		want   []model.SourcedPickle
	}{
		{
			name:   "in the plan's order, whatever the order finished",
			events: []model.Event{finished(scenario(b, 0)), model.RunFinishedEvent{}, finished(scenario(a, 1)), finished(scenario(a, 0))},
			want:   []model.SourcedPickle{scenario(a, 0), scenario(a, 1), scenario(b, 0)},
		},
		{
			name:   "a re-parsed scenario carries the planned one",
			events: []model.Event{finished(reparsed(a.Pickles[0].Location.Line))},
			want:   []model.SourcedPickle{scenario(a, 0)},
		},
		{
			name:   "a scenario that is not planned keeps its own",
			events: []model.Event{finished(reparsed(99))},
			want:   []model.SourcedPickle{reparsed(99)},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Arrange
			plan, recorded := newRecordingPlan(t, "", "")

			// Act
			plan.Events.Publish(model.RunStartedEvent{Scenarios: planned})
			for _, e := range tt.events {
				plan.Events.Publish(e)
			}
			gotPlanned, got := recorded()

			// Assert
			assert.Equal(t, planned, gotPlanned)
			scenarios := make([]model.SourcedPickle, 0, len(got))
			for _, r := range got {
				scenarios = append(scenarios, r.Scenario)
			}
			assert.Equal(t, tt.want, scenarios)
		})
	}
}
