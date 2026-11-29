package runner

import (
	"context"
	"time"

	"github.com/raitonbl/sauron/cli/internal/service"
)

// runAdmission ends the run's admission and tells of the drain and the cancel. A channel it has
// announced is set to nil, which never fires.
type runAdmission struct {
	// submit runs the watcher as a task of the global pool.
	submit           func(task func()) error
	publish          func(service.Event)
	drain, cancelled <-chan struct{}
	// stop ends the run's admission.
	stop context.CancelCauseFunc
}

// admit gives the run's admission, which ends with ctx, or with errDrained as its cause once
// the drain is closed. Its watcher publishes the drain and ctx's cancel, each
// once, the drain first when both are seen at once; stopAdmitting ends the admission and
// waits for the watcher, so neither follows RunFinishedEvent. A drain closed before the run starts
// ends the admission before admit returns, so no scenario takes a slot while the watcher has
// yet to see it. A refused watcher ends the admission and returns the error.
func (a *runAdmission) admit(ctx context.Context) (admission context.Context, stopAdmitting func(), err error) {
	admission, stop := context.WithCancelCause(ctx)
	a.cancelled, a.stop = ctx.Done(), stop
	select {
	case <-a.drain:
		a.announce()
	default:
	}
	stopped, watched := make(chan struct{}), make(chan struct{})
	if err := a.submit(func() {
		defer close(watched)
		a.watch(stopped)
	}); err != nil {
		stop(err)
		return admission, nil, err
	}
	return admission, func() {
		stop(nil)
		close(stopped)
		<-watched
	}, nil
}

// watch announces what fires until stopped, and what has fired by then.
func (a *runAdmission) watch(stopped <-chan struct{}) {
	for {
		select {
		case <-a.drain:
		case <-a.cancelled:
		case <-stopped:
			for a.announce() {
			}
			return
		}
		for a.announce() {
		}
	}
}

// announce tells of one closed channel, the drain first, and says whether it did.
func (a *runAdmission) announce() bool {
	select {
	case <-a.drain:
		a.publish(service.RunDrainingEvent{At: time.Now()})
		a.stop(errDrained)
		a.drain = nil
		return true
	default:
	}
	select {
	case <-a.cancelled:
		a.publish(service.RunCancellingEvent{At: time.Now()})
		a.cancelled = nil
		return true
	default:
	}
	return false
}
