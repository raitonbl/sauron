package runner

import (
	"time"

	"github.com/cucumber/godog"

	"github.com/raitonbl/sauron/cli/internal/service"
)

type engineActivityEventPublisher struct {
	publish func(service.Event)
	sources featureSources
}

// The integration's step hooks run inside stepEventPublisher's, so the event comes between the step's start and its end.
func (a *engineActivityEventPublisher) report(p *godog.Scenario, activity service.EngineActivity) {
	a.publish(service.ScenarioEngineActivityChangedEvent{Scenario: a.sources.sourcedPickle(p), Activity: activity, At: time.Now()})
}
