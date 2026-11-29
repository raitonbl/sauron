package runner

import (
	"context"
	"errors"
	"fmt"
	"sync/atomic"
	"time"

	"github.com/cucumber/godog"

	"github.com/raitonbl/sauron/cli/internal/service"
)

// scenarioEventPublisher turns one suite's godog scenario hooks into the scenario's start and end,
// which it publishes through the run's feature publisher.
type scenarioEventPublisher struct {
	features *featureEventPublisher
	sources  featureSources
	// runCtx is the suite's ctx: once it is done, the run is being cancelled.
	runCtx context.Context
	// finished counts the ScenarioFinishedEvent of the scenarios godog ran.
	finished atomic.Int64
}

// finishedDecorator is the outermost decorator: its Before hook names the scenario for every decorator
// inside it, and it sends ScenarioFinishedEvent after the cleanup, for a skipped scenario too.
// godog runs the After hooks with the failing step, before the hooks of the steps it skips
// after it, so the event waits for the last step's hooks.
func (l *scenarioEventPublisher) finishedDecorator() scenarioDecorator {
	return scenarioDecoratorFunc(func(next scenarioHooks) scenarioHooks {
		return func(s *scenarioHookState, dir service.FeatureDir, report service.ActivityReporter, sc *godog.ScenarioContext) {
			sc.Before(func(ctx context.Context, p *godog.Scenario) (context.Context, error) {
				s.pickle, s.scenario = p, l.sources.scenario(p)
				return ctx, nil
			})
			next(s, dir, report, sc)
			sc.StepContext().After(func(ctx context.Context, st *godog.Step, status godog.StepResultStatus, _ error) (context.Context, error) {
				l.stepDone(s, st, status)
				return ctx, nil
			})
			sc.After(func(ctx context.Context, _ *godog.Scenario, err error) (context.Context, error) {
				result := l.classifyOutcome(err, s.undefined, l.timedOut(ctx), l.cancelledAtCleanup(s))
				result.Scenario = s.scenario
				if s.lastStep {
					l.publishFinished(s, result)
					return ctx, nil
				}
				s.pending = &result
				return ctx, nil
			})
		}
	})
}

// stepDone keeps the first undefined step's text and, at the last step, publishes the result
// the cleanup left pending.
func (l *scenarioEventPublisher) stepDone(s *scenarioHookState, st *godog.Step, status godog.StepResultStatus) {
	if status == godog.StepUndefined && s.undefined == "" {
		s.undefined = st.Text
	}
	if st.Id != s.pickle.Steps[len(s.pickle.Steps)-1].Id {
		return
	}
	s.lastStep = true
	if s.pending != nil {
		l.publishFinished(s, *s.pending)
	}
}

// startedDecorator sends ScenarioStartedEvent once the scenario has its slot and its span.
func (l *scenarioEventPublisher) startedDecorator() scenarioDecorator {
	return scenarioDecoratorFunc(func(next scenarioHooks) scenarioHooks {
		return func(s *scenarioHookState, dir service.FeatureDir, report service.ActivityReporter, sc *godog.ScenarioContext) {
			sc.Before(func(ctx context.Context, _ *godog.Scenario) (context.Context, error) {
				s.started = time.Now()
				l.features.scenarioStarted(service.ScenarioStartedEvent{Scenario: s.scenario, TraceID: s.traceID, At: s.started})
				return ctx, nil
			})
			next(s, dir, report, sc)
		}
	})
}

func (l *scenarioEventPublisher) publishFinished(s *scenarioHookState, result service.ScenarioResult) {
	at := time.Now()
	if !s.started.IsZero() {
		result.Duration = at.Sub(s.started)
	}
	result.Step, result.StepStatus = s.step, s.stepStatus
	l.features.scenarioFinished(service.ScenarioFinishedEvent{Result: result, At: at})
	l.finished.Add(1)
}

// cancelledAtCleanup is s.cancelled when a step did not pass, and whether the run is being
// cancelled now otherwise.
func (l *scenarioEventPublisher) cancelledAtCleanup(s *scenarioHookState) bool {
	if s.stepStatus == "" || s.stepStatus == service.StepStatusPassed {
		return l.runCtx.Err() != nil
	}
	return s.cancelled
}

// stepless finishes a scenario without steps, which godog fails before any hook runs. Once
// the run's admission has ended, it is skipped with the cause, like the scenarios that have
// steps.
func (l *scenarioEventPublisher) stepless(s service.Scenario, admission context.Context) {
	result := service.ScenarioResult{
		Outcome: service.OutcomeErrored,
		Reason:  service.OutcomeReasonNoSteps,
		Err:     fmt.Errorf("%w: %q", errNoSteps, s.Name),
	}
	if admission.Err() != nil {
		result = l.classifyOutcome(skipped(context.Cause(admission)), "", false, false)
	}
	result.Scenario = s
	l.features.scenarioFinished(service.ScenarioFinishedEvent{Result: result, At: time.Now()})
}

func (l *scenarioEventPublisher) timedOut(ctx context.Context) bool {
	return ctx.Value(timedOutKey{}) != nil
}

// classifyOutcome reads the error godog accumulated for a scenario, its steps' and every
// hook's; undefined is the text of its first undefined step, timedOut says whether its own
// timeout ran out, and cancelled whether the run's cancel ended it.
func (l *scenarioEventPublisher) classifyOutcome(err error, undefined string, timedOut, cancelled bool) service.ScenarioResult {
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
