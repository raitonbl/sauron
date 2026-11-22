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

// interval is the time between two probes.
const interval = 5 * time.Second

var (
	// ErrExpired is returned, with context.DeadlineExceeded, when the deadline passes
	// before the probe is done. A negated expectation treats it as success.
	ErrExpired = errors.New("watch: expired")
	// errNoDeadline is returned when the ctx has no deadline, so a watch can never
	// run forever.
	errNoDeadline = errors.New("watch: ctx has no deadline")
)

// Probe looks at the watched thing once. done ends the watch with v; a non-nil error
// ends it at once.
type Probe[T any] func(ctx context.Context) (v T, done bool, err error)

// Until calls probe at once, then after each interval, until probe is done or fails,
// or ctx ends.
//
// When the deadline passes, Until returns the last value probe saw, so the caller can
// say what it was still waiting for, and an error wrapping ErrExpired and
// context.DeadlineExceeded. When ctx is canceled, it returns the last value and
// ctx.Err().
func Until[T any](ctx context.Context, probe Probe[T]) (T, error) {
	var last T
	if _, ok := ctx.Deadline(); !ok {
		return last, errNoDeadline
	}
	for {
		v, done, err := probe(ctx)
		if ctx.Err() != nil {
			return last, ended(ctx)
		}
		if err != nil {
			return v, err
		}
		if done {
			return v, nil
		}
		last = v
		select {
		case <-ctx.Done():
			return last, ended(ctx)
		case <-time.After(interval):
		}
	}
}

// ended is the error of a watch whose ctx is done.
func ended(ctx context.Context) error {
	if !errors.Is(ctx.Err(), context.DeadlineExceeded) {
		return fmt.Errorf("watch: %w", ctx.Err())
	}
	return fmt.Errorf("%w: %w", ErrExpired, ctx.Err())
}
