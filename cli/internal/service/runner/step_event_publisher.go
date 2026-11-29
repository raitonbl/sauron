package runner

import (
	"context"
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/cucumber/godog"

	"github.com/raitonbl/sauron/cli/internal/service"
)

// stepEventPublisher turns godog's step hooks into step events, and keeps in the scenarioHookState the
// step the scenario stopped at. It runs inside scenarioEventPublisher.finishedDecorator, which names the
// scenario.
type stepEventPublisher struct {
	publish func(service.Event)
	// runCtx is the suite's ctx: once it is done, the run is being cancelled.
	runCtx context.Context
}

func (l *stepEventPublisher) decorate(next scenarioHooks) scenarioHooks {
	return func(s *scenarioHookState, dir service.FeatureDir, report service.ActivityReporter, sc *godog.ScenarioContext) {
		sc.StepContext().Before(func(ctx context.Context, st *godog.Step) (context.Context, error) {
			l.publish(service.StepStartedEvent{Scenario: s.scenario, Index: stepIndexOf(s.pickle, st), SpanID: spanIDOf(ctx), At: time.Now()})
			return ctx, nil
		})
		next(s, dir, report, sc)
		sc.StepContext().After(func(ctx context.Context, st *godog.Step, status godog.StepResultStatus, err error) (context.Context, error) {
			index := stepIndexOf(s.pickle, st)
			cancelling := l.runCtx.Err() != nil
			stepStatus, err := stepOutcomeOf(index, st, status, err, cancelling)
			if stepStatus != service.StepStatusSkipped {
				s.step, s.stepStatus = index+1, stepStatus
				s.cancelled = cancelling && stepStatus != service.StepStatusPassed
			}
			l.publish(service.StepFinishedEvent{Scenario: s.scenario, Index: index, Status: stepStatus, Err: err, At: time.Now()})
			return ctx, nil
		})
	}
}

// godogSetupFailedPrefix starts the error godog hands the first step, which then never runs, when a
// Before scenario hook failed.
const godogSetupFailedPrefix = "before scenario hook failed: "

// stepOutcomeOf is how the step at index ended, and its error: a first step that godog handed a
// failed setup's error never ran, so it is skipped; one that failed once the run was cancelled
// was interrupted by the cancel.
func stepOutcomeOf(index int, st *godog.Step, status godog.StepResultStatus, err error, cancelled bool) (service.StepStatus, error) {
	if index == 0 && err != nil && strings.HasPrefix(err.Error(), godogSetupFailedPrefix) {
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

// stepIndexOf is st's 0-based index in p, by its id.
func stepIndexOf(p *godog.Scenario, st *godog.Step) int {
	return slices.IndexFunc(p.Steps, func(s *godog.Step) bool { return s.Id == st.Id })
}
