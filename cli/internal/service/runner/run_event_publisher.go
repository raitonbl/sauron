package runner

import (
	"context"
	"time"

	"github.com/raitonbl/sauron/cli/internal/service"
)

// runEventPublisher publishes the run's start, drain, cancel and end. A channel it has announced
// is set to nil, which never fires.
type runEventPublisher struct {
	publish func(service.Event)
	// files is nil when the plan asks for no report.
	files            *telemetryFiles
	drain, cancelled <-chan struct{}
	// stop ends the run's admission.
	stop context.CancelCauseFunc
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

// admit gives the run's admission, which ends with ctx, or with errDrained as its cause once
// the drain is closed. Its watcher publishes the drain and ctx's cancel, each
// once, the drain first when both are seen at once; stopAdmitting ends the admission and
// waits for the watcher, so neither follows RunFinishedEvent. A drain closed before the run starts
// ends the admission before admit returns, so no scenario takes a slot while the watcher has
// yet to see it.
func (l *runEventPublisher) admit(ctx context.Context) (admission context.Context, stopAdmitting func()) {
	admission, stop := context.WithCancelCause(ctx)
	l.cancelled, l.stop = ctx.Done(), stop
	select {
	case <-l.drain:
		l.announce()
	default:
	}
	stopped, watched := make(chan struct{}), make(chan struct{})
	go func() {
		defer close(watched)
		l.watch(stopped)
	}()
	return admission, func() {
		stop(nil)
		close(stopped)
		<-watched
	}
}

// watch announces what fires until stopped, and what has fired by then.
func (l *runEventPublisher) watch(stopped <-chan struct{}) {
	for {
		select {
		case <-l.drain:
		case <-l.cancelled:
		case <-stopped:
			for l.announce() {
			}
			return
		}
		for l.announce() {
		}
	}
}

// announce tells of one closed channel, the drain first, and says whether it did.
func (l *runEventPublisher) announce() bool {
	select {
	case <-l.drain:
		l.publish(service.RunDrainingEvent{At: time.Now()})
		l.stop(errDrained)
		l.drain = nil
		return true
	default:
	}
	select {
	case <-l.cancelled:
		l.publish(service.RunCancellingEvent{At: time.Now()})
		l.cancelled = nil
		return true
	default:
	}
	return false
}
