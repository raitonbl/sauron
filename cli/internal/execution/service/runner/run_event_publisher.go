package runner

import (
	"time"

	"github.com/raitonbl/sauron/cli/internal/execution/model"
)

type runEventPublisher struct {
	publish func(model.Event)
	files   *telemetryFiles
}

// Opens the run's telemetry files first: they are open before anything of the run is exported.
func (l *runEventPublisher) started(e model.RunStartedEvent) {
	if l.files != nil {
		l.files.openRun()
	}
	l.publish(e)
}

func (l *runEventPublisher) finished(err error) {
	l.publish(model.RunFinishedEvent{Err: err, At: time.Now()})
}
