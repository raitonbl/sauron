package runner

import (
	"time"

	"github.com/cucumber/godog"

	"github.com/raitonbl/sauron/cli/internal/execution/model"
)

// Publishes each of the two events once, around everything else of the suite. It has no lock:
// its methods run one after the other, on the suite runner's goroutine or godog's main one.
type groupEventPublisher struct {
	publish func(model.Event)
	group   string
	// godog never sees the scenarios without steps.
	finishSteplessScenarios func()
	ran                     struct{ started, stepless, finished bool }
}

func (l *groupEventPublisher) register(sc *godog.TestSuiteContext) {
	sc.BeforeSuite(l.started)
	sc.AfterSuite(l.finished)
}

func (l *groupEventPublisher) started() {
	if !l.ran.started {
		l.ran.started = true
		l.publish(model.GroupStartedEvent{Group: l.group, At: time.Now()})
	}
	if !l.ran.stepless {
		l.ran.stepless = true
		l.finishSteplessScenarios()
	}
}

func (l *groupEventPublisher) finished() {
	if l.ran.finished {
		return
	}
	l.ran.finished = true
	l.publish(model.GroupFinishedEvent{Group: l.group, At: time.Now()})
}

// godog calls neither suite hook when it cannot read the suite, and is not run at all for a suite of stepless scenarios.
func (l *groupEventPublisher) complete() {
	l.started()
	l.finished()
}
