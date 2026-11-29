package runner

import (
	"context"
	"io"
	"sync"
	"testing"

	"github.com/cucumber/godog"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.opentelemetry.io/otel/attribute"
	sdktrace "go.opentelemetry.io/otel/sdk/trace"
	"go.opentelemetry.io/otel/sdk/trace/tracetest"
	"go.opentelemetry.io/otel/trace"

	"github.com/raitonbl/sauron/cli/internal/service"
)

// spanSteps binds `step <name>`, whose call opens the span "call <name>", and `fails`; its
// cleanup opens the span "cleanup <scenario>". Both spans start from the ctx godog gives.
func spanSteps(tracer trace.Tracer) service.ScenarioInitializer {
	return func(_ service.FeatureDir, _ service.ActivityReporter, sc *godog.ScenarioContext) {
		sc.Step(`^step (\w+)$`, func(ctx context.Context, name string) error {
			_, span := tracer.Start(ctx, "call "+name)
			span.End()
			return nil
		})
		sc.Step(`^fails$`, func() error { return errBoom })
		sc.After(func(ctx context.Context, p *godog.Scenario, _ error) (context.Context, error) {
			_, span := tracer.Start(ctx, "cleanup "+p.Name)
			span.End()
			return ctx, nil
		})
	}
}

// endedAtFinish records every event and, at each ScenarioFinishedEvent, the
// spans exported by then.
type endedAtFinish struct {
	exporter *tracetest.InMemoryExporter
	mu       sync.Mutex
	events   []service.Event
	ended    map[string]map[trace.SpanID]bool
}

func (m *endedAtFinish) Notify(e service.Event) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.events = append(m.events, e)
	if finished, ok := e.(service.ScenarioFinishedEvent); ok {
		ended := map[trace.SpanID]bool{}
		for _, s := range m.exporter.GetSpans() {
			ended[s.SpanContext.SpanID()] = true
		}
		m.ended[finished.Result.Scenario.Name] = ended
	}
}

// exportedSpans are the spans exported, by name and by span id.
type exportedSpans struct {
	byName map[string]tracetest.SpanStub
	byID   map[trace.SpanID]tracetest.SpanStub
}

func indexSpans(spans tracetest.SpanStubs) exportedSpans {
	exported := exportedSpans{byName: map[string]tracetest.SpanStub{}, byID: map[trace.SpanID]tracetest.SpanStub{}}
	for _, s := range spans {
		exported.byName[s.Name] = s
		exported.byID[s.SpanContext.SpanID()] = s
	}
	return exported
}

// assertScenarioSpans checks the spans of one scenario, whose steps made calls, and records
// its trace in traces to tell that no two scenarios share one.
func assertScenarioSpans(t *testing.T, exported exportedSpans, monitor *endedAtFinish, scenario string, calls []string, traces map[trace.TraceID]bool) {
	t.Helper()
	byName, byID := exported.byName, exported.byID
	run := byName["run"]
	cleanup, ok := byName["cleanup "+scenario]
	require.True(t, ok, "scenario %s: its cleanup ran under a span", scenario)
	scenarioSpan, ok := byID[cleanup.Parent.SpanID()]
	require.True(t, ok, "scenario %s: the cleanup's parent is exported", scenario)
	assert.False(t, scenarioSpan.Parent.IsValid(), "scenario %s: the cleanup runs directly in the scenario's span, a root", scenario)
	assert.Equal(t, scenarioSpan.SpanContext.TraceID(), cleanup.SpanContext.TraceID())

	traceID := scenarioSpan.SpanContext.TraceID()
	assert.NotEqual(t, run.SpanContext.TraceID(), traceID, "scenario %s: not in the run's trace", scenario)
	assert.False(t, traces[traceID], "scenario %s: a trace of its own", scenario)
	traces[traceID] = true
	linked := make([]trace.SpanContext, 0, len(scenarioSpan.Links))
	for _, l := range scenarioSpan.Links {
		linked = append(linked, l.SpanContext)
	}
	assert.Contains(t, linked, run.SpanContext, "scenario %s: linked to the run's span", scenario)

	stepSpans := map[trace.SpanID]bool{}
	for _, name := range calls {
		call, ok := byName["call "+name]
		require.True(t, ok, "step %s ran", name)
		stepSpan, ok := byID[call.Parent.SpanID()]
		require.True(t, ok, "step %s: the call's parent is exported", name)
		assert.Equal(t, scenarioSpan.SpanContext.SpanID(), stepSpan.Parent.SpanID(), "step %s: its span is a child of the scenario's, not of the previous step's", name)
		assert.Equal(t, traceID, stepSpan.SpanContext.TraceID())
		assert.False(t, stepSpans[stepSpan.SpanContext.SpanID()], "step %s: a span of its own", name)
		stepSpans[stepSpan.SpanContext.SpanID()] = true
	}

	assert.True(t, monitor.ended[scenario][scenarioSpan.SpanContext.SpanID()], "scenario %s: its span ended before ScenarioFinishedEvent", scenario)
	var started []string
	for _, e := range monitor.events {
		if s, ok := e.(service.ScenarioStartedEvent); ok && s.Scenario.Name == scenario {
			started = append(started, s.TraceID)
		}
	}
	assert.Equal(t, []string{traceID.String()}, started, "scenario %s: ScenarioStartedEvent carries its trace id", scenario)
}

// runSpannedSuite runs feature on godog, under ctx, through the scenario's and step's publishers around
// spanDecorator, publishing its events to publish.
func runSpannedSuite(t *testing.T, ctx context.Context, tracer trace.Tracer, feature string, publish func(service.Event)) {
	t.Helper()
	features := []service.Feature{newFeature(t, "f.feature", feature)}
	in, err := newGodogSuiteInput(suiteOf(t, features...))
	require.NoError(t, err)
	scenarios := &scenarioEventPublisher{
		features: newFeatureEventPublisher(publish, plannedScenariosOf(features)),
		sources:  in.sources,
		runCtx:   t.Context(),
	}
	runChained(t, ctx, in, (&godogSuiteRunner{}).decorateInitializer(spanSteps(tracer),
		scenarios.finishedDecorator(),
		&spanDecorator{tracer: tracer},
		scenarios.startedDecorator(),
		&stepEventPublisher{publish: publish, runCtx: t.Context()}))
}

// runChained runs in's features on godog, under ctx, with initializer.
func runChained(t *testing.T, ctx context.Context, in godogSuiteInput, initializer service.ScenarioInitializer) {
	t.Helper()
	dir := t.TempDir()
	suite := godog.TestSuite{
		Name: "sauron",
		ScenarioInitializer: func(sc *godog.ScenarioContext) {
			initializer(func(string) (string, error) { return dir, nil }, func(*godog.Scenario, service.EngineActivity) {}, sc)
		},
		Options: &godog.Options{
			DefaultContext:  ctx,
			Strict:          true,
			Format:          "progress",
			Output:          io.Discard,
			FeatureContents: in.features,
			Concurrency:     1,
			FS:              emptyFS{},
		},
	}
	suite.Run()
}

// TestSpanDecoratorWritesTheTraceID checks the scenarioHookState a decorator inside spanDecorator sees
// in its Before hook: the scenario span's trace id, "" with a tracer that records none.
func TestSpanDecoratorWritesTheTraceID(t *testing.T) {
	const feature = "Feature: f\n  Scenario: a\n    Given step a1\n"
	exporter := tracetest.NewInMemoryExporter()
	tests := []struct {
		name   string
		tracer trace.Tracer
		// want is the trace id expected, from the spans exported.
		want func() string
	}{
		{
			name:   "a recording tracer: the scenario span's trace id",
			tracer: sdktrace.NewTracerProvider(sdktrace.WithSyncer(exporter)).Tracer("test"),
			want: func() string {
				return indexSpans(exporter.GetSpans()).byName["scenario a"].SpanContext.TraceID().String()
			},
		},
		{
			name:   "a no-op tracer: no trace id",
			tracer: noopTracer,
			want:   func() string { return "" },
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Arrange
			in, err := newGodogSuiteInput(suiteOf(t, newFeature(t, "f.feature", feature)))
			require.NoError(t, err)
			got := []string{}
			following := scenarioDecoratorFunc(func(next scenarioHooks) scenarioHooks {
				return func(s *scenarioHookState, dir service.FeatureDir, report service.ActivityReporter, sc *godog.ScenarioContext) {
					sc.Before(func(ctx context.Context, _ *godog.Scenario) (context.Context, error) {
						got = append(got, s.traceID)
						return ctx, nil
					})
					next(s, dir, report, sc)
				}
			})

			// Act
			runChained(t, t.Context(), in, (&godogSuiteRunner{}).decorateInitializer(spanSteps(tt.tracer), &spanDecorator{tracer: tt.tracer}, following))

			// Assert
			assert.Equal(t, []string{tt.want()}, got)
		})
	}
}

// TestSpanDecorator runs features on godog, through the publishers' decorators
// around spanDecorator, under a run's span, and checks the spans exported and
// the events sent.
func TestSpanDecorator(t *testing.T) {
	tests := []struct {
		name    string
		feature string
		// wantCalls are, by scenario, the step calls that ran.
		wantCalls map[string][]string
		wantErr   error
		wantMsg   string
	}{
		{
			name:      "one scenario: its own trace, each step under the scenario",
			feature:   "Feature: f\n  Scenario: a\n    Given step a1\n    When step a2\n    Then step a3\n",
			wantCalls: map[string][]string{"a": {"a1", "a2", "a3"}},
		},
		{
			name: "two scenarios: a trace each, both linked to the run",
			feature: "Feature: f\n" +
				"  Scenario: a\n    Given step a1\n    Then step a2\n" +
				"  Scenario: b\n    Given step b1\n    Then step b2\n",
			wantCalls: map[string][]string{"a": {"a1", "a2"}, "b": {"b1", "b2"}},
		},
		{
			name:      "a failing step: the scenario's span still ends before ScenarioFinishedEvent",
			feature:   "Feature: f\n  Scenario: a\n    Given step a1\n    When fails\n    Then step a3\n",
			wantCalls: map[string][]string{"a": {"a1"}},
			wantErr:   errBoom,
			wantMsg:   "boom",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Arrange
			exporter := tracetest.NewInMemoryExporter()
			provider := sdktrace.NewTracerProvider(sdktrace.WithSyncer(exporter))
			tracer := provider.Tracer("test")
			monitor := &endedAtFinish{exporter: exporter, ended: map[string]map[trace.SpanID]bool{}}
			ctx, runSpan := tracer.Start(t.Context(), "run")

			// Act
			runSpannedSuite(t, ctx, tracer, tt.feature, monitor.Notify)
			runSpan.End()

			// Assert
			exported := indexSpans(exporter.GetSpans())
			traces := map[trace.TraceID]bool{}
			for scenario, calls := range tt.wantCalls {
				assertScenarioSpans(t, exported, monitor, scenario, calls, traces)
			}
			results := resultsOf(monitor.events)
			require.Len(t, results, len(tt.wantCalls))
			if tt.wantErr == nil {
				for _, r := range results {
					assert.NoError(t, r.Err)
				}
				return
			}
			assert.ErrorIs(t, results[0].Err, tt.wantErr)
			assert.ErrorContains(t, results[0].Err, tt.wantMsg)
		})
	}
}

// TestStepSpanIndexAndID checks each step span's index attribute and that StepStartedEvent carries
// the step span's id, "" with a tracer that records none.
func TestStepSpanIndexAndID(t *testing.T) {
	const feature = "Feature: f\n  Scenario: a\n    Given step a1\n    When step a2\n    Then step a3\n"
	tests := []struct {
		name string
		// recorded says whether the tracer records spans.
		recorded bool
	}{
		{name: "a recording tracer: the step span's id and index", recorded: true},
		{name: "a no-op tracer: no span id", recorded: false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Arrange
			exporter := tracetest.NewInMemoryExporter()
			tracer := noopTracer
			if tt.recorded {
				tracer = sdktrace.NewTracerProvider(sdktrace.WithSyncer(exporter)).Tracer("test")
			}
			publish, events := recordEvents()

			// Act
			runSpannedSuite(t, t.Context(), tracer, feature, publish)

			// Assert
			stepSpans := map[string]tracetest.SpanStub{}
			for _, s := range exporter.GetSpans() {
				stepSpans[s.Name] = s
			}
			spanIDs := stepSpanIDsOf(events())
			require.Len(t, spanIDs, 3)
			for i, name := range []string{"step step a1", "step step a2", "step step a3"} {
				span, ok := stepSpans[name]
				require.Equal(t, tt.recorded, ok, "step %d has a span only when recorded", i)
				wantID := ""
				if ok {
					wantID = span.SpanContext.SpanID().String()
					assert.Contains(t, span.Attributes, attribute.Int(service.StepIndexAttribute, i), "step %d: its index", i)
				}
				assert.Equal(t, wantID, spanIDs[i], "step %d: StepStartedEvent carries its span's id", i)
			}
		})
	}
}

// stepSpanIDsOf keeps the span ids of events' StepStartedEvent, in the order sent.
func stepSpanIDsOf(events []service.Event) []string {
	var ids []string
	for _, e := range events {
		if started, ok := e.(service.StepStartedEvent); ok {
			ids = append(ids, started.SpanID)
		}
	}
	return ids
}
