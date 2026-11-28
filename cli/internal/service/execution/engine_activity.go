package execution

import (
	"time"

	"github.com/cucumber/godog"

	"github.com/raitonbl/sauron/cli/internal/service"
)

// engineActivity publishes what the integration reports of a scenario's work on its engine.
type engineActivity struct {
	publish func(service.Event)
	sources scenarioSources
}

// report is the reporter the initializer is handed. The integration's step hooks run inside
// stepLifecycle's, so the event comes between the step's start and its end.
func (a *engineActivity) report(p *godog.Scenario, activity service.EngineActivity) {
	a.publish(service.ScenarioEngineActivityChangedEvent{Scenario: a.sources.scenario(p), Activity: activity, At: time.Now()})
}
