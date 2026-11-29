package runner

import (
	"time"

	"github.com/cucumber/godog"

	"github.com/raitonbl/sauron/cli/internal/service"
)

// engineActivityEventPublisher publishes what the integration reports of a scenario's work on its engine.
type engineActivityEventPublisher struct {
	publish func(service.Event)
	sources featureSources
}

// report is the reporter the initializer is handed. The integration's step hooks run inside
// stepEventPublisher's, so the event comes between the step's start and its end.
func (a *engineActivityEventPublisher) report(p *godog.Scenario, activity service.EngineActivity) {
	a.publish(service.ScenarioEngineActivityChangedEvent{Scenario: a.sources.scenario(p), Activity: activity, At: time.Now()})
}
