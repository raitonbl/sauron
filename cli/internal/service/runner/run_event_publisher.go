package runner

import (
	"time"

	"github.com/raitonbl/sauron/cli/internal/service"
)

// runEventPublisher publishes the run's start and end.
type runEventPublisher struct {
	publish func(service.Event)
	// files is nil when the plan asks for no report.
	files *telemetryFiles
}

// started opens the run's telemetry files, then publishes e: they are open before anything of
// the run is exported.
func (l *runEventPublisher) started(e service.RunStartedEvent) {
	if l.files != nil {
		l.files.openRun()
	}
	l.publish(e)
}

func (l *runEventPublisher) finished(err error) {
	l.publish(service.RunFinishedEvent{Err: err, At: time.Now()})
}
