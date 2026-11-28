package cmd

import "sync/atomic"

type options struct {
	drain *drain
}

type Option func(*options)

// WithDrain hands closed to every command built with this option. Closed while a run's use case
// runs, it drains that run; closed at any other time, it cancels the command. termDrains, when not
// nil, is set while the server runs, so that a first SIGTERM drains as a first Ctrl+C does.
func WithDrain(closed <-chan struct{}, termDrains *atomic.Bool) Option {
	return func(o *options) { o.drain = &drain{closed: closed, termDrains: termDrains} }
}

// newOptions is called once, in New: every command shares its drain.
func newOptions(opts []Option) options {
	var o options
	for _, opt := range opts {
		opt(&o)
	}
	return o
}
