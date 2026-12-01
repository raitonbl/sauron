package runner

import (
	"time"

	"github.com/raitonbl/sauron/cli/internal/service"
)

type runEventPublisher struct {
	publish func(service.Event)
	files   *telemetryFiles
}

// Opens the run's telemetry files first: they are open before anything of the run is exported.
func (l *runEventPublisher) started(e service.RunStartedEvent) {
	if l.files != nil {
		l.files.openRun()
	}
	l.publish(e)
}

func (l *runEventPublisher) finished(err error) {
	l.publish(service.RunFinishedEvent{Err: err, At: time.Now()})
}
