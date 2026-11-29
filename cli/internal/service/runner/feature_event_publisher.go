package runner

import "github.com/raitonbl/sauron/cli/internal/service"

// featureEventPublisher is the run's: every suite publishes its scenarios' start and end through it.
type featureEventPublisher struct {
	publish func(service.Event)
	// feature is the feature id by scenario Location.
	feature map[string]string
	// left is the scenarios yet to finish, by feature id.
	left    map[string]int
	started map[string]bool
	// turn is held while publishing, so a feature's events come around its scenarios'. It is
	// taken before the run's delivery turn, never the reverse.
	turn chan struct{}
}

func newFeatureEventPublisher(publish func(service.Event), planned []service.PlannedScenario) *featureEventPublisher {
	l := &featureEventPublisher{
		publish: publish,
		feature: make(map[string]string, len(planned)),
		left:    make(map[string]int),
		started: make(map[string]bool),
		turn:    make(chan struct{}, 1),
	}
	for _, p := range planned {
		l.feature[p.Scenario.Location()] = p.FeatureID
		l.left[p.FeatureID]++
	}
	return l
}

// scenarioStarted publishes e, after its feature's FeatureStartedEvent when it is the feature's
// first.
func (l *featureEventPublisher) scenarioStarted(e service.ScenarioStartedEvent) {
	l.turn <- struct{}{}
	defer func() { <-l.turn }()
	id, planned := l.feature[e.Scenario.Location()]
	if planned && !l.started[id] {
		l.started[id] = true
		l.publish(service.FeatureStartedEvent{FeatureID: id, At: e.At})
	}
	l.publish(e)
}

// scenarioFinished publishes e, then its feature's FeatureFinishedEvent when it is the feature's
// last: a feature none of whose scenarios started finishes too.
func (l *featureEventPublisher) scenarioFinished(e service.ScenarioFinishedEvent) {
	l.turn <- struct{}{}
	defer func() { <-l.turn }()
	l.publish(e)
	id, planned := l.feature[e.Result.Scenario.Location()]
	if !planned {
		return
	}
	l.left[id]--
	if l.left[id] == 0 {
		l.publish(service.FeatureFinishedEvent{FeatureID: id, At: e.At})
	}
}
