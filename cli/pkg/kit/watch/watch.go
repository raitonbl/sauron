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

// DefaultInterval is the time between two probes when WithInterval is not given.
const DefaultInterval = 5 * time.Second

var (
	// ErrExpired is returned, with context.DeadlineExceeded, when the deadline passes
	// before the probe is done. A negated expectation treats it as success.
	ErrExpired = errors.New("watch: expired")
	// ErrNoDeadline is returned when the ctx has no deadline, so a watch can never
	// run forever.
	ErrNoDeadline = errors.New("watch: ctx has no deadline")
	// ErrInvalidOption is returned when an option is given a value it cannot take.
	ErrInvalidOption = errors.New("watch: invalid option")
)

// Probe looks at the watched thing once. done ends the watch with v; a non-nil error
// ends it at once, unless WithRetryOn accepts it.
type Probe[T any] func(ctx context.Context) (v T, done bool, err error)

// Option configures Until.
type Option func(*options)

type options struct {
	interval time.Duration
	max      time.Duration
	retryOn  func(error) bool
}

// WithInterval sets the time between two probes. It must be positive.
func WithInterval(d time.Duration) Option {
	return func(o *options) { o.interval = d }
}

// WithBackoff doubles the interval after each probe, up to max, which must not be
// below the interval.
func WithBackoff(maxInterval time.Duration) Option {
	return func(o *options) { o.max = maxInterval }
}

// WithRetryOn keeps watching when the probe fails with an error retry accepts, such
// as a rate limit or a server error. Each adapter classifies its own client's errors.
func WithRetryOn(retry func(error) bool) Option {
	return func(o *options) { o.retryOn = retry }
}

// Until calls probe at once, then after each interval, until probe is done or fails,
// or ctx ends.
//
// When the deadline passes, Until returns the last value probe saw, so the caller can
// say what it was still waiting for, and an error wrapping ErrExpired,
// context.DeadlineExceeded and the last retried error, if any. When ctx is canceled,
// it returns the last value and ctx.Err().
func Until[T any](ctx context.Context, probe Probe[T], opts ...Option) (T, error) {
	var last T
	o, err := newOptions(opts)
	if err != nil {
		return last, err
	}
	if _, ok := ctx.Deadline(); !ok {
		return last, ErrNoDeadline
	}
	interval := o.interval
	var retried error
	for {
		v, done, err := probe(ctx)
		if ctx.Err() != nil {
			return last, ended(ctx, retried)
		}
		switch {
		case err == nil:
			last, retried = v, nil
			if done {
				return v, nil
			}
		case o.retryOn != nil && o.retryOn(err):
			retried = err
		default:
			return v, err
		}
		select {
		case <-ctx.Done():
			return last, ended(ctx, retried)
		case <-time.After(interval):
		}
		if o.max > 0 {
			interval = min(interval*2, o.max)
		}
	}
}

func newOptions(opts []Option) (options, error) {
	o := options{interval: DefaultInterval}
	for _, opt := range opts {
		opt(&o)
	}
	if o.interval <= 0 {
		return o, fmt.Errorf("%w: interval %s is not positive", ErrInvalidOption, o.interval)
	}
	if o.max != 0 && o.max < o.interval {
		return o, fmt.Errorf("%w: backoff %s is below the interval %s", ErrInvalidOption, o.max, o.interval)
	}
	return o, nil
}

// ended is the error of a watch whose ctx is done.
func ended(ctx context.Context, retried error) error {
	if !errors.Is(ctx.Err(), context.DeadlineExceeded) {
		return fmt.Errorf("watch: %w", ctx.Err())
	}
	err := fmt.Errorf("%w: %w", ErrExpired, ctx.Err())
	if retried != nil {
		return errors.Join(err, retried)
	}
	return err
}
