package runner

import (
	"context"
	"fmt"
	"strings"
	"time"

	"github.com/cucumber/godog"

	"github.com/raitonbl/sauron/cli/internal/execution/model"
	"github.com/raitonbl/sauron/cli/internal/execution/service"
)

// Also keeps in the scenarioHookState the step the scenario stopped at.
type stepEventPublisher struct {
	publish func(model.Event)
	runCtx  context.Context
}

func (l *stepEventPublisher) decorate(next scenarioHookRegistrar) scenarioHookRegistrar {
	return func(s *scenarioHookState, dir service.FeatureWorkDirFunc, report service.ActivityReporter, sc *godog.ScenarioContext) {
		sc.StepContext().Before(func(ctx context.Context, st *godog.Step) (context.Context, error) {
			l.publish(model.StepStartedEvent{Scenario: s.sourcedPickle, Index: stepIndexOf(s.pickle, st), SpanID: l.spanIDOf(ctx), At: time.Now()})
			return ctx, nil
		})
		next(s, dir, report, sc)
		sc.StepContext().After(func(ctx context.Context, st *godog.Step, status godog.StepResultStatus, err error) (context.Context, error) {
			index := stepIndexOf(s.pickle, st)
			cancelling := l.runCtx.Err() != nil
			stepStatus, err := l.stepStatusOf(index, st, status, err, cancelling)
			if stepStatus != model.StepStatusSkipped {
				s.lastStepNumber, s.lastStepStatus = index+1, stepStatus
				s.cancelled = cancelling && stepStatus != model.StepStatusPassed
			}
			l.publish(model.StepFinishedEvent{Scenario: s.sourcedPickle, Index: index, Status: stepStatus, Err: err, At: time.Now()})
			return ctx, nil
		})
	}
}

// Starts the error godog hands the first step, which then never runs, when a
// Before scenario hook failed.
const godogSetupFailedPrefix = "before scenario hook failed: "

// A first step that godog handed a failed setup's error never ran, so it is skipped;
// one that failed once the run was cancelled was interrupted by the cancel.
func (l *stepEventPublisher) stepStatusOf(index int, st *godog.Step, status godog.StepResultStatus, err error, cancelled bool) (model.StepStatus, error) {
	if index == 0 && err != nil && strings.HasPrefix(err.Error(), godogSetupFailedPrefix) {
		return model.StepStatusSkipped, nil
	}
	switch status {
	case godog.StepPassed:
		return model.StepStatusPassed, err
	case godog.StepSkipped:
		return model.StepStatusSkipped, err
	case godog.StepUndefined:
		return model.StepStatusErrored, fmt.Errorf("%w: %q", errNotImplemented, st.Text)
	case godog.StepPending:
		return model.StepStatusErrored, err
	}
	if cancelled {
		return model.StepStatusCancelled, err
	}
	return model.StepStatusFailed, err
}
