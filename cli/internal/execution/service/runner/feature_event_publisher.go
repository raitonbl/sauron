package runner

import "github.com/raitonbl/sauron/cli/internal/execution/model"

// One per run, shared by its suites: a feature file's scenarios can be in several.
type featureEventPublisher struct {
	publish               func(model.Event)
	featureIDByLocation   map[string]string
	unfinishedByFeatureID map[string]int
	startedFeatures       map[string]bool
	// Held while publishing, so a feature's events come around its scenarios'. It is
	// taken before the run's delivery turn, never the reverse.
	turn chan struct{}
}

func newFeatureEventPublisher(publish func(model.Event), planned []model.Scenario) *featureEventPublisher {
	l := &featureEventPublisher{
		publish:               publish,
		featureIDByLocation:   make(map[string]string, len(planned)),
		unfinishedByFeatureID: make(map[string]int),
		startedFeatures:       make(map[string]bool),
		turn:                  make(chan struct{}, 1),
	}
	for _, p := range planned {
		l.featureIDByLocation[p.Pickle.Location()] = p.FeatureID
		l.unfinishedByFeatureID[p.FeatureID]++
	}
	return l
}

func (l *featureEventPublisher) scenarioStarted(e model.ScenarioStartedEvent) {
	l.turn <- struct{}{}
	defer func() { <-l.turn }()
	id, planned := l.featureIDByLocation[e.Scenario.Location()]
	if planned && !l.startedFeatures[id] {
		l.startedFeatures[id] = true
		l.publish(model.FeatureStartedEvent{FeatureID: id, At: e.At})
	}
	l.publish(e)
}

// A feature none of whose scenarios started still gets its FeatureFinishedEvent.
func (l *featureEventPublisher) scenarioFinished(e model.ScenarioFinishedEvent) {
	l.turn <- struct{}{}
	defer func() { <-l.turn }()
	l.publish(e)
	id, planned := l.featureIDByLocation[e.Result.Scenario.Location()]
	if !planned {
		return
	}
	l.unfinishedByFeatureID[id]--
	if l.unfinishedByFeatureID[id] == 0 {
		l.publish(model.FeatureFinishedEvent{FeatureID: id, At: e.At})
	}
}
