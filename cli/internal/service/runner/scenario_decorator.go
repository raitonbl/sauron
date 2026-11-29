package runner

import (
	"time"

	"github.com/cucumber/godog"

	"github.com/raitonbl/sauron/cli/internal/service"
)

// scenarioHookState is one scenario's state, shared by its decorators: decorateInitializer makes one
// per call of the initializer, so no decorator keeps a scenario's state in its own value.
type scenarioHookState struct {
	// pickle and scenario name the scenario; scenarioEventPublisher.finishedDecorator writes them in the
	// scenario's first Before hook, so every decorator inside it may read them.
	pickle   *godog.Scenario
	scenario service.Scenario
	// traceID is the scenario's trace, "" when its span has none; spanDecorator writes it in
	// the scenario's Before hook.
	traceID string
	// started is when the scenario started, zero when it never did.
	started time.Time
	// step is the 1-based number of the last step that ran and was not skipped, and stepStatus
	// how it ended.
	step       int
	stepStatus service.StepStatus
	// timedOut says the scenario's own timeout ran out; timeoutDecorator writes it in its After hook,
	// which runs before the scenario publisher's.
	timedOut bool
	// cancelled says whether the run was cancelled when the first step that did not pass
	// finished; scenarioEventPublisher decides it at the cleanup when no step failed.
	cancelled bool
	// undefined is the text of the scenario's first undefined step.
	undefined string
	// lastStep says that the last step's hooks ran.
	lastStep bool
	// pending is the result of a scenario whose cleanup ran before its last step's hooks.
	pending *service.ScenarioResult
}

// scenarioHooks registers the hooks of one scenario, whose state is s.
type scenarioHooks func(s *scenarioHookState, dir service.FeatureDir, report service.ActivityReporter, sc *godog.ScenarioContext)

// scenarioDecorator wraps the hooks of a scenario with one concern of the run. It registers
// its Before hooks, lets next register its own, then registers its After hooks: godog runs
// every hook in the order registered, so a decorator's hooks surround next's. godog calls the
// initializer once per scenario, and a suite at a concurrency above 1 calls it from several
// goroutines: what belongs to one scenario lives in s or in the values of one decorate call.
type scenarioDecorator interface {
	decorate(next scenarioHooks) scenarioHooks
}

type scenarioDecoratorFunc func(next scenarioHooks) scenarioHooks

func (f scenarioDecoratorFunc) decorate(next scenarioHooks) scenarioHooks { return f(next) }
