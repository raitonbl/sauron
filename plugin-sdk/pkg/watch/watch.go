// Package watch polls a service until what it watches is done, fails, or runs out of
// time. Adapters use it for every expectation that waits: a workflow to appear, a job
// to reach WAITING or a final status. A CLI receives no webhooks, so it polls.
//
// The time a watch has is the deadline of the ctx it is given, which the method that
// waits sets from its own timeout; it is never a parameter.
package watch

import (
	"context"
	"errors"
	"fmt"
	"time"
)

// interval is the time between two probes when WithInterval is not given.
const interval = 5 * time.Second

var (
	// ErrExpired is returned, with context.DeadlineExceeded, when the deadline passes
	// before the probe is done. A negated expectation treats it as success.
	ErrExpired = errors.New("watch: expired")
	// errNoDeadline is returned when the ctx has no deadline, so a watch can never
	// run forever.
	errNoDeadline = errors.New("watch: ctx has no deadline")
)

// Option changes how a watch waits between probes.
type Option func(*schedule)

// schedule is the wait after the first probe, the most a wait grows to, and who hears of
// each probe that keeps the watch waiting.
type schedule struct {
	initial, max time.Duration
	progress     []func(ctx context.Context, attempt int, pending string)
}

// WithInterval waits initial after the first probe, then doubles the wait up to max.
// initial equal to max is a fixed interval. A non-positive initial keeps the default;
// a max below initial is initial.
func WithInterval(initial, max time.Duration) Option {
	return func(s *schedule) {
		if initial > 0 {
			s.initial, s.max = initial, max
		}
	}
}

// WithProgress calls report after each probe that keeps the watch waiting, with the
// probe's number, from 1, and the text of its ErrNotYet error.
func WithProgress(report func(ctx context.Context, attempt int, pending string)) Option {
	return func(s *schedule) { s.progress = append(s.progress, report) }
}

// Probe looks at the watched thing once. A nil error ends the watch with v, an error
// that is ErrNotYet keeps it waiting, and any other error ends it at once.
type Probe[T any] func(ctx context.Context) (T, error)

// Until calls probe at once, then after each interval, until probe is done or fails,
// or ctx ends. The interval is fixed unless WithInterval is given.
//
// When the deadline passes, Until returns the last value probe saw, so the caller can
// say what it was still waiting for, and an error wrapping ErrExpired and
// context.DeadlineExceeded. When ctx is canceled, it returns the last value and
// ctx.Err().
func Until[T any](ctx context.Context, probe Probe[T], opts ...Option) (T, error) {
	var last T
	if _, ok := ctx.Deadline(); !ok {
		return last, errNoDeadline
	}
	s := schedule{initial: interval, max: interval}
	for _, opt := range opts {
		opt(&s)
	}
	wait := s.initial
	for attempt := 1; ; attempt++ {
		v, err := probe(ctx)
		if ctx.Err() != nil {
			return last, ended(ctx)
		}
		if !errors.Is(err, ErrNotYet) {
			return v, err
		}
		last = v
		for _, report := range s.progress {
			report(ctx, attempt, err.Error())
		}
		select {
		case <-ctx.Done():
			return last, ended(ctx)
		case <-time.After(wait):
		}
		wait = min(wait*2, max(s.max, s.initial))
	}
}

// ended is the error of a watch whose ctx is done.
func ended(ctx context.Context) error {
	if !errors.Is(ctx.Err(), context.DeadlineExceeded) {
		return fmt.Errorf("watch: %w", ctx.Err())
	}
	return fmt.Errorf("%w: %w", ErrExpired, ctx.Err())
}
