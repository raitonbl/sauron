package execution

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"
	"sync/atomic"
	"time"

	"github.com/cucumber/godog"
	"go.opentelemetry.io/otel/trace"

	"github.com/raitonbl/sauron/cli/internal/service"
)

var (
	errSetup   = errors.New("executor")
	errSkipped = errors.New("executor: run cancelled")
	errDrained = errors.New("executor: run drained")
	errNoSteps = errors.New("executor: scenario has no steps")
)

// scenarioEventTracker turns one suite's godog hooks into events for monitor. Its decorators
// share each scenario's progress through the scenario's ctx.
type scenarioEventTracker struct {
	monitor service.Monitor
	sources scenarioSources
	// finished counts the ScenarioFinishedEvent of the scenarios godog ran.
	finished atomic.Int64
	// run is the suite's ctx: once it is done, the run is being cancelled.
	run context.Context
}

// scenarioProgress is what withStartAndStepEventsDecorator tells withFinishedEventDecorator.
type scenarioProgress struct {
	started time.Time
	// step is the 1-based number of the last step that ran and was not skipped.
	step int
	// stepStatus is how that step ended.
	stepStatus service.StepStatus
	// cancelled says whether the run was cancelled when the first step that did not pass
	// finished; withFinishedEventDecorator decides it at the cleanup when no step failed.
	cancelled bool
}

type scenarioProgressKey struct{}

// withFinishedEventDecorator sends ScenarioFinishedEvent after the cleanup, for a skipped scenario
// too. godog runs the After hooks with the failing step, before the hooks of the steps it
// skips after it, so the event waits for the last step's hooks.
func (t *scenarioEventTracker) withFinishedEventDecorator(next service.ScenarioInitializer) service.ScenarioInitializer {
	return func(dir service.FeatureDir, report service.ActivityReporter, sc *godog.ScenarioContext) {
		progress := &scenarioProgress{}
		var (
			pickle        *godog.Scenario
			undefined     string
			lastStepDone  bool
			pendingResult *service.ScenarioResult
		)
		sc.Before(func(ctx context.Context, p *godog.Scenario) (context.Context, error) {
			pickle = p
			return context.WithValue(ctx, scenarioProgressKey{}, progress), nil
		})
		next(dir, report, sc)
		sc.StepContext().After(func(ctx context.Context, st *godog.Step, status godog.StepResultStatus, _ error) (context.Context, error) {
			if status == godog.StepUndefined && undefined == "" {
				undefined = st.Text
			}
			if st.Id != pickle.Steps[len(pickle.Steps)-1].Id {
				return ctx, nil
			}
			lastStepDone = true
			if pendingResult != nil {
				t.finish(*pendingResult, progress)
			}
			return ctx, nil
		})
		sc.After(func(ctx context.Context, p *godog.Scenario, err error) (context.Context, error) {
			result := classifyOutcome(err, undefined, timedOut(ctx), t.cancelledAtCleanup(progress))
			result.Scenario = t.sources.scenario(p)
			if lastStepDone {
				t.finish(result, progress)
				return ctx, nil
			}
			pendingResult = &result
			return ctx, nil
		})
	}
}

func (t *scenarioEventTracker) finish(result service.ScenarioResult, progress *scenarioProgress) {
	at := time.Now()
	if !progress.started.IsZero() {
		result.Duration = at.Sub(progress.started)
	}
	result.Step, result.StepStatus = progress.step, progress.stepStatus
	t.monitor.Notify(service.ScenarioFinishedEvent{Result: result, At: at})
	t.finished.Add(1)
}

// withStartAndStepEventsDecorator runs inside withFinishedEventDecorator, which gives it the
// scenario's progress.
func (t *scenarioEventTracker) withStartAndStepEventsDecorator(next service.ScenarioInitializer) service.ScenarioInitializer {
	return func(dir service.FeatureDir, report service.ActivityReporter, sc *godog.ScenarioContext) {
		var (
			scenario service.Scenario
			progress *scenarioProgress
		)
		indexOf := func(st *godog.Step) int { return stepIndexOf(scenario.Pickle, st) }
		sc.Before(func(ctx context.Context, p *godog.Scenario) (context.Context, error) {
			scenario = t.sources.scenario(p)
			progress, _ = ctx.Value(scenarioProgressKey{}).(*scenarioProgress)
			progress.started = time.Now()
			t.monitor.Notify(service.ScenarioStartedEvent{Scenario: scenario, TraceID: traceIDOf(ctx), At: progress.started})
			return ctx, nil
		})
		sc.StepContext().Before(func(ctx context.Context, st *godog.Step) (context.Context, error) {
			t.monitor.Notify(service.StepStartedEvent{Scenario: scenario, Index: indexOf(st), SpanID: spanIDOf(ctx), At: time.Now()})
			return ctx, nil
		})
		next(dir, report, sc)
		sc.StepContext().After(func(ctx context.Context, st *godog.Step, status godog.StepResultStatus, err error) (context.Context, error) {
			index := indexOf(st)
			cancelling := t.cancelling()
			stepStatus, err := stepOutcomeOf(index, st, status, err, cancelling)
			if stepStatus != service.StepStatusSkipped {
				progress.step, progress.stepStatus = index+1, stepStatus
				progress.cancelled = cancelling && stepStatus != service.StepStatusPassed
			}
			t.monitor.Notify(service.StepFinishedEvent{Scenario: scenario, Index: index, Status: stepStatus, Err: err, At: time.Now()})
			return ctx, nil
		})
	}
}

// reportActivity is the reporter the initializer is handed. The integration's step hooks run inside
// withStartAndStepEventsDecorator's, so the event comes between the step's start and its end.
func (t *scenarioEventTracker) reportActivity(p *godog.Scenario, activity service.EngineActivity) {
	t.monitor.Notify(service.ScenarioEngineActivityChangedEvent{Scenario: t.sources.scenario(p), Activity: activity, At: time.Now()})
}

// godogSetupFailed starts the error godog hands the first step, which then never runs, when a
// Before scenario hook failed.
const godogSetupFailed = "before scenario hook failed: "

// stepOutcomeOf is how the step at index ended, and its error: a first step that godog handed a
// failed setup's error never ran, so it is skipped; one that failed once the run was cancelled
// was interrupted by the cancel.
func stepOutcomeOf(index int, st *godog.Step, status godog.StepResultStatus, err error, cancelled bool) (service.StepStatus, error) {
	if index == 0 && err != nil && strings.HasPrefix(err.Error(), godogSetupFailed) {
		return service.StepStatusSkipped, nil
	}
	switch status {
	case godog.StepPassed:
		return service.StepStatusPassed, err
	case godog.StepSkipped:
		return service.StepStatusSkipped, err
	case godog.StepUndefined:
		return service.StepStatusErrored, fmt.Errorf("%w: %q", service.ErrNotImplemented, st.Text)
	case godog.StepPending:
		return service.StepStatusErrored, err
	}
	if cancelled {
		return service.StepStatusCancelled, err
	}
	return service.StepStatusFailed, err
}

func (t *scenarioEventTracker) cancelling() bool {
	return t.run.Err() != nil
}

// cancelledAtCleanup is progress.cancelled when a step did not pass, and whether the run is
// being cancelled now otherwise.
func (t *scenarioEventTracker) cancelledAtCleanup(progress *scenarioProgress) bool {
	if progress.stepStatus == "" || progress.stepStatus == service.StepStatusPassed {
		return t.cancelling()
	}
	return progress.cancelled
}

// trackStepless finishes a scenario without steps, which godog fails before any hook runs.
// Once the run's admission has ended, it is skipped with the cause, like the scenarios that
// have steps.
func (t *scenarioEventTracker) trackStepless(s service.Scenario, admission context.Context) {
	result := service.ScenarioResult{
		Outcome: service.OutcomeErrored,
		Reason:  service.OutcomeReasonNoSteps,
		Err:     fmt.Errorf("%w: %q", errNoSteps, s.Name),
	}
	if admission.Err() != nil {
		result = classifyOutcome(skipped(context.Cause(admission)), "", false, false)
	}
	result.Scenario = s
	t.monitor.Notify(service.ScenarioFinishedEvent{Result: result, At: time.Now()})
}

// traceIDOf is the id of the trace ctx's span is in, "" when it has none.
func traceIDOf(ctx context.Context) string {
	if sc := trace.SpanContextFromContext(ctx); sc.HasTraceID() {
		return sc.TraceID().String()
	}
	return ""
}

// spanIDOf is the id of ctx's span, "" when it has none.
func spanIDOf(ctx context.Context) string {
	if sc := trace.SpanContextFromContext(ctx); sc.HasSpanID() {
		return sc.SpanID().String()
	}
	return ""
}

// stepIndexOf is st's 0-based index in p, by its id.
func stepIndexOf(p *godog.Scenario, st *godog.Step) int {
	return slices.IndexFunc(p.Steps, func(s *godog.Step) bool { return s.Id == st.Id })
}

// classifyOutcome reads the error godog accumulated for a scenario, its steps' and every
// hook's; undefined is the text of its first undefined step, timedOut says whether its own
// timeout ran out, and cancelled whether the run's cancel ended it.
func classifyOutcome(err error, undefined string, timedOut, cancelled bool) service.ScenarioResult {
	switch {
	case err == nil:
		return service.ScenarioResult{Outcome: service.OutcomePassed}
	case errors.Is(err, errDrained):
		return service.ScenarioResult{Outcome: service.OutcomeSkipped, Reason: service.OutcomeReasonDrained, Err: err}
	case errors.Is(err, errSkipped), cancelled:
		return service.ScenarioResult{Outcome: service.OutcomeCancelled, Err: err}
	case errors.Is(err, godog.ErrUndefined) && undefined != "":
		notImplemented := fmt.Errorf("%w: %q", service.ErrNotImplemented, undefined)
		// godog wraps the undefined step's error once; anything else joined it.
		if errors.Unwrap(err) != godog.ErrUndefined { //nolint:errorlint // the bare error, not one wrapping it
			notImplemented = errors.Join(notImplemented, err)
		}
		return service.ScenarioResult{Outcome: service.OutcomeErrored, Reason: service.OutcomeReasonUndefined, Err: notImplemented}
	case errors.Is(err, godog.ErrUndefined):
		return service.ScenarioResult{Outcome: service.OutcomeErrored, Reason: service.OutcomeReasonUndefined, Err: err}
	case errors.Is(err, godog.ErrPending), errors.Is(err, errSetup):
		return service.ScenarioResult{Outcome: service.OutcomeErrored, Err: err}
	case timedOut:
		return service.ScenarioResult{Outcome: service.OutcomeFailed, Reason: service.OutcomeReasonTimedOut, Err: err}
	default:
		return service.ScenarioResult{Outcome: service.OutcomeFailed, Err: err}
	}
}
