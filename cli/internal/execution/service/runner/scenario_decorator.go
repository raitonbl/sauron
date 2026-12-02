package runner

import (
	"time"

	"github.com/cucumber/godog"

	"github.com/raitonbl/sauron/cli/internal/execution/model"
	"github.com/raitonbl/sauron/cli/internal/execution/service"
)

// One per call of the decorated initializer, shared by its decorators: no decorator keeps a scenario's state in its own value.
type scenarioHookState struct {
	// Written by finishedDecorator in the scenario's first Before hook, so every decorator inside it may read them.
	pickle        *godog.Scenario
	sourcedPickle model.SourcedPickle
	// "" when the scenario's span has no trace; written by spanDecorator in its Before hook.
	traceID string
	// Zero when the scenario never started.
	startedAt time.Time
	// 1-based; a skipped step does not count.
	lastStepNumber int
	lastStepStatus model.StepStatus
	// The scenario's own timeout ran out; written by timeoutDecorator's After hook, which runs before the scenario publisher's.
	timedOut bool
	// Whether the run was cancelled when the first step that did not pass
	// finished; scenarioEventPublisher decides it at the cleanup when no step failed.
	cancelled              bool
	firstUndefinedStepText string
	lastStepHooksRan       bool
	// Held when the cleanup ran before the last step's hooks.
	deferredResult *model.ScenarioResult
}

type scenarioHookRegistrar func(s *scenarioHookState, dir service.FeatureWorkDirFunc, report service.ActivityReporter, sc *godog.ScenarioContext)

// A decorator registers its Before hooks, lets next register its own, then registers its After hooks: godog runs hooks
// in the order registered, so a decorator's hooks surround next's. A suite at a concurrency above 1 calls the initializer
// from several goroutines: what belongs to one scenario lives in s or in the values of one decorate call.
type scenarioDecorator interface {
	decorate(next scenarioHookRegistrar) scenarioHookRegistrar
}

type scenarioDecoratorFunc func(next scenarioHookRegistrar) scenarioHookRegistrar

func (f scenarioDecoratorFunc) decorate(next scenarioHookRegistrar) scenarioHookRegistrar {
	return f(next)
}
