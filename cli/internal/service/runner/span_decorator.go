package runner

import (
	"context"

	"github.com/cucumber/godog"
	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/trace"

	"github.com/raitonbl/sauron/cli/internal/app/telemetry"
	"github.com/raitonbl/sauron/cli/internal/service"
)

// stepIndexAttribute is the step span's attribute holding the step's 0-based index.
const stepIndexAttribute = "sauron.step.index"

// spanDecorator gives each scenario a trace of its own, linked to the run's span, and each
// of its steps a span under the scenario's: what the integration records in a step, and in
// the cleanup, nests under them. Its After hook is registered after next's, so the span ends
// once the cleanup has run, and before any event of the scenario's end.
type spanDecorator struct{ tracer trace.Tracer }

func (d *spanDecorator) decorate(next scenarioHooks) scenarioHooks {
	return func(s *scenarioHookState, dir service.FeatureDir, report service.ActivityReporter, sc *godog.ScenarioContext) {
		spans := &scenarioSpans{tracer: d.tracer}
		sc.Before(func(ctx context.Context, p *godog.Scenario) (context.Context, error) {
			ctx = spans.start(ctx, p)
			s.traceID = d.traceIDOf(ctx)
			return ctx, nil
		})
		sc.StepContext().Before(func(ctx context.Context, st *godog.Step) (context.Context, error) {
			return spans.startStep(ctx, st), nil
		})
		next(s, dir, report, sc)
		sc.StepContext().After(func(ctx context.Context, _ *godog.Step, _ godog.StepResultStatus, err error) (context.Context, error) {
			return spans.endStep(ctx, err), nil
		})
		sc.After(func(ctx context.Context, _ *godog.Scenario, err error) (context.Context, error) {
			spans.end(err)
			return ctx, nil
		})
	}
}

// scenarioSpans is the open spans of one scenario. The steps godog skips once the scenario's
// After hooks ran get none: the nil spans make the step methods a no-op for them.
type scenarioSpans struct {
	tracer         trace.Tracer
	pickle         *godog.Scenario
	scenario, step trace.Span
}

func (s *scenarioSpans) start(ctx context.Context, p *godog.Scenario) context.Context {
	s.pickle = p
	ctx, s.scenario = s.tracer.Start(ctx, "scenario "+p.Name, trace.WithNewRoot(), trace.WithLinks(trace.LinkFromContext(ctx)))
	return ctx
}

func (s *scenarioSpans) startStep(ctx context.Context, st *godog.Step) context.Context {
	if s.scenario == nil {
		return ctx
	}
	ctx, s.step = s.tracer.Start(trace.ContextWithSpan(ctx, s.scenario), "step "+st.Text,
		trace.WithAttributes(attribute.Int(stepIndexAttribute, stepIndexOf(s.pickle, st))))
	return ctx
}

// endStep puts the scenario's span back in ctx, so the next step and the cleanup start under it.
func (s *scenarioSpans) endStep(ctx context.Context, err error) context.Context {
	if s.step == nil {
		return ctx
	}
	telemetry.End(s.step, err)
	s.step = nil
	return trace.ContextWithSpan(ctx, s.scenario)
}

func (s *scenarioSpans) end(err error) {
	telemetry.End(s.scenario, err)
	s.scenario = nil
}

// traceIDOf is the id of the trace ctx's span is in, "" when it has none.
func (d *spanDecorator) traceIDOf(ctx context.Context) string {
	if sc := trace.SpanContextFromContext(ctx); sc.HasTraceID() {
		return sc.TraceID().String()
	}
	return ""
}

// spanIDOf is the id of ctx's span, "" when it has none.
func (l *stepEventPublisher) spanIDOf(ctx context.Context) string {
	if sc := trace.SpanContextFromContext(ctx); sc.HasSpanID() {
		return sc.SpanID().String()
	}
	return ""
}
