package runner

import (
	"context"
	"errors"
	"fmt"
	"sync/atomic"
	"time"

	"github.com/cucumber/godog"

	"github.com/raitonbl/sauron/cli/internal/execution/model"
	"github.com/raitonbl/sauron/cli/internal/execution/service"
)

type scenarioEventPublisher struct {
	featurePublisher *featureEventPublisher
	sources          featureSources
	// The suite's ctx: once it is done, the run is being cancelled.
	runCtx context.Context
	// Only the scenarios godog ran.
	finishedCount atomic.Int64
}

// The outermost decorator: its Before hook names the scenario for every decorator inside it. godog runs the After hooks
// with the failing step, before the hooks of the steps it then skips, so ScenarioFinishedEvent waits for the last step's hooks.
func (l *scenarioEventPublisher) finishedDecorator() scenarioDecorator {
	return scenarioDecoratorFunc(func(next scenarioHookRegistrar) scenarioHookRegistrar {
		return func(s *scenarioHookState, dir service.FeatureWorkDirFunc, report service.ActivityReporter, sc *godog.ScenarioContext) {
			sc.Before(func(ctx context.Context, p *godog.Scenario) (context.Context, error) {
				s.pickle, s.sourcedPickle = p, l.sources.sourcedPickle(p)
				return ctx, nil
			})
			next(s, dir, report, sc)
			sc.StepContext().After(func(ctx context.Context, st *godog.Step, status godog.StepResultStatus, _ error) (context.Context, error) {
				l.stepDone(s, st, status)
				return ctx, nil
			})
			sc.After(func(ctx context.Context, _ *godog.Scenario, err error) (context.Context, error) {
				result := l.classifyOutcome(err, s.firstUndefinedStepText, s.timedOut, l.cancelledAtCleanup(s))
				result.Scenario = s.sourcedPickle
				if s.lastStepHooksRan {
					l.publishFinished(s, result)
					return ctx, nil
				}
				s.deferredResult = &result
				return ctx, nil
			})
		}
	})
}

func (l *scenarioEventPublisher) stepDone(s *scenarioHookState, st *godog.Step, status godog.StepResultStatus) {
	if status == godog.StepUndefined && s.firstUndefinedStepText == "" {
		s.firstUndefinedStepText = st.Text
	}
	if st.Id != s.pickle.Steps[len(s.pickle.Steps)-1].Id {
		return
	}
	s.lastStepHooksRan = true
	if s.deferredResult != nil {
		l.publishFinished(s, *s.deferredResult)
	}
}

// Sends ScenarioStartedEvent once the scenario has its slot and its span.
func (l *scenarioEventPublisher) startedDecorator() scenarioDecorator {
	return scenarioDecoratorFunc(func(next scenarioHookRegistrar) scenarioHookRegistrar {
		return func(s *scenarioHookState, dir service.FeatureWorkDirFunc, report service.ActivityReporter, sc *godog.ScenarioContext) {
			sc.Before(func(ctx context.Context, _ *godog.Scenario) (context.Context, error) {
				s.startedAt = time.Now()
				l.featurePublisher.scenarioStarted(model.ScenarioStartedEvent{Scenario: s.sourcedPickle, TraceID: s.traceID, At: s.startedAt})
				return ctx, nil
			})
			next(s, dir, report, sc)
		}
	})
}

func (l *scenarioEventPublisher) publishFinished(s *scenarioHookState, result model.ScenarioResult) {
	at := time.Now()
	if !s.startedAt.IsZero() {
		result.Duration = at.Sub(s.startedAt)
	}
	result.LastStepNumber, result.LastStepStatus = s.lastStepNumber, s.lastStepStatus
	l.featurePublisher.scenarioFinished(model.ScenarioFinishedEvent{Result: result, At: at})
	l.finishedCount.Add(1)
}

// Returns s.cancelled when a step did not pass, and whether the run is being
// cancelled now otherwise.
func (l *scenarioEventPublisher) cancelledAtCleanup(s *scenarioHookState) bool {
	if s.lastStepStatus == "" || s.lastStepStatus == model.StepStatusPassed {
		return l.runCtx.Err() != nil
	}
	return s.cancelled
}

// Once the run's admission has ended, a stepless scenario is skipped with the cause, like the others.
func (l *scenarioEventPublisher) finishStepless(s model.SourcedPickle, admission context.Context) {
	result := model.ScenarioResult{
		Outcome: model.OutcomeErrored,
		Reason:  model.OutcomeReasonNoSteps,
		Err:     fmt.Errorf("%w: %q", errNoSteps, s.Name),
	}
	if admission.Err() != nil {
		result = l.classifyOutcome(admissionEndedError(context.Cause(admission)), "", false, false)
	}
	result.Scenario = s
	l.featurePublisher.scenarioFinished(model.ScenarioFinishedEvent{Result: result, At: time.Now()})
}

// err is what godog accumulated for the scenario: its steps' errors and every hook's.
func (l *scenarioEventPublisher) classifyOutcome(err error, undefined string, timedOut, cancelled bool) model.ScenarioResult {
	switch {
	case err == nil:
		return model.ScenarioResult{Outcome: model.OutcomePassed}
	case errors.Is(err, errDrained):
		return model.ScenarioResult{Outcome: model.OutcomeSkipped, Reason: model.OutcomeReasonDrained, Err: err}
	case errors.Is(err, errRunCancelled), cancelled:
		return model.ScenarioResult{Outcome: model.OutcomeCancelled, Err: err}
	case errors.Is(err, godog.ErrUndefined) && undefined != "":
		notImplemented := fmt.Errorf("%w: %q", errNotImplemented, undefined)
		// godog wraps the undefined step's error once; anything else joined it.
		if errors.Unwrap(err) != godog.ErrUndefined { //nolint:errorlint // the bare error, not one wrapping it
			notImplemented = errors.Join(notImplemented, err)
		}
		return model.ScenarioResult{Outcome: model.OutcomeErrored, Reason: model.OutcomeReasonUndefined, Err: notImplemented}
	case errors.Is(err, godog.ErrUndefined):
		return model.ScenarioResult{Outcome: model.OutcomeErrored, Reason: model.OutcomeReasonUndefined, Err: err}
	case errors.Is(err, godog.ErrPending), errors.Is(err, errSetup):
		return model.ScenarioResult{Outcome: model.OutcomeErrored, Err: err}
	case timedOut:
		return model.ScenarioResult{Outcome: model.OutcomeFailed, Reason: model.OutcomeReasonTimedOut, Err: err}
	default:
		return model.ScenarioResult{Outcome: model.OutcomeFailed, Err: err}
	}
}
