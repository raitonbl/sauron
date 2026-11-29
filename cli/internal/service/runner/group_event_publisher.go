package runner

import (
	"time"

	"github.com/cucumber/godog"

	"github.com/raitonbl/sauron/cli/internal/service"
)

// groupEventPublisher publishes a suite's GroupStartedEvent and GroupFinishedEvent, once each,
// around everything else of the suite. Its methods run one after the other, on the suite
// runner's goroutine or godog's main one: it has no lock.
type groupEventPublisher struct {
	publish func(service.Event)
	// group is "" for the ungrouped suite.
	group string
	// stepless finishes the suite's scenarios without steps, which godog never sees.
	stepless func()
	ran      struct{ started, stepless, finished bool }
}

func (l *groupEventPublisher) register(sc *godog.TestSuiteContext) {
	sc.BeforeSuite(l.started)
	sc.AfterSuite(l.finished)
}

func (l *groupEventPublisher) started() {
	if !l.ran.started {
		l.ran.started = true
		l.publish(service.GroupStartedEvent{Group: l.group, At: time.Now()})
	}
	if !l.ran.stepless {
		l.ran.stepless = true
		l.stepless()
	}
}

func (l *groupEventPublisher) finished() {
	if l.ran.finished {
		return
	}
	l.ran.finished = true
	l.publish(service.GroupFinishedEvent{Group: l.group, At: time.Now()})
}

// complete runs what godog's suite hooks did not: godog calls neither when it cannot read
// the suite, and it is not run at all for a suite without a scenario that has steps.
func (l *groupEventPublisher) complete() {
	l.started()
	l.finished()
}
