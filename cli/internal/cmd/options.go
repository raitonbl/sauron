package cmd

import (
	"sync/atomic"

	"github.com/raitonbl/sauron/cli/internal/integration/builtin/process"
)

// Activity is what a command is doing: it decides what a first signal does.
type Activity int32

const (
	Idle    Activity = iota // a first signal cancels the command
	Running                 // a run's use case runs: a first SIGINT drains the run
	Serving                 // the server runs: a first SIGINT or SIGTERM drains it
)

// State is the command's Activity: New's commands set it, the process's signal handler reads it.
// It also holds the process groups of every step the process runs, so the process can kill them
// before it ends.
type State struct {
	activity atomic.Int32
	groups   process.Groups
}

// Load is Idle for a nil State.
func (s *State) Load() Activity {
	if s == nil {
		return Idle
	}
	return Activity(s.activity.Load())
}

// Groups is a fresh, unshared value for a nil State.
func (s *State) Groups() *process.Groups {
	if s == nil {
		return new(process.Groups)
	}
	return &s.groups
}

// KillGroups kills nothing for a nil State.
func (s *State) KillGroups() {
	if s != nil {
		s.groups.Kill()
	}
}

func (s *State) store(a Activity) {
	s.activity.Store(int32(a))
}

type options struct {
	drain *drain
}

type Option func(*options)

// WithDrain hands closed to every command built with this option: a run or the server drains once
// it closes. The commands publish their Activity in state, when not nil, for the closer to read.
func WithDrain(closed <-chan struct{}, state *State) Option {
	return func(o *options) { o.drain = &drain{closed: closed, state: state} }
}

// newOptions is called once, in New: every command shares its drain.
func newOptions(opts []Option) options {
	var o options
	for _, opt := range opts {
		opt(&o)
	}
	return o
}
