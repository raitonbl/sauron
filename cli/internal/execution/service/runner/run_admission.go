package runner

import (
	"context"
	"time"

	"github.com/raitonbl/sauron/cli/internal/execution/model"
)

// A channel it has announced is set to nil, which never fires.
type runAdmission struct {
	submitToAppPondPool func(task func()) error
	publish             func(model.Event)
	drain, cancelled    <-chan struct{}
	endAdmission        context.CancelCauseFunc
	stopped, watched    chan struct{}
}

// The admission ends with ctx, or with errDrained as its cause once the drain is closed. The watcher publishes the
// drain and ctx's cancel once each, the drain first when both fire at once; stopAdmitting waits for it, so neither
// follows RunFinishedEvent. A drain closed before the run starts ends the admission before admit returns, so no
// scenario takes a slot meanwhile. A refused watcher ends the admission and returns the error.
func (a *runAdmission) admit(ctx context.Context) (context.Context, error) {
	admission, stop := context.WithCancelCause(ctx)
	a.cancelled, a.endAdmission = ctx.Done(), stop
	select {
	case <-a.drain:
		a.announce()
	default:
	}
	stopped, watched := make(chan struct{}), make(chan struct{})
	if err := a.submitToAppPondPool(func() {
		defer close(watched)
		a.watch(stopped)
	}); err != nil {
		stop(err)
		return admission, err
	}
	a.stopped, a.watched = stopped, watched
	return admission, nil
}

// Returns at once when admit's watcher was refused.
func (a *runAdmission) stopAdmitting() {
	a.endAdmission(nil)
	if a.watched == nil {
		return
	}
	close(a.stopped)
	<-a.watched
}

// Announces what fires until stopped, and what has fired by then.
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

// Tells of one closed channel, the drain first, and says whether it did.
func (a *runAdmission) announce() bool {
	select {
	case <-a.drain:
		a.publish(model.RunDrainingEvent{At: time.Now()})
		a.endAdmission(errDrained)
		a.drain = nil
		return true
	default:
	}
	select {
	case <-a.cancelled:
		a.publish(model.RunCancellingEvent{At: time.Now()})
		a.cancelled = nil
		return true
	default:
	}
	return false
}
