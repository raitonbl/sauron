package cmd

import (
	"sync/atomic"

	"github.com/raitonbl/sauron/cli/internal/integration/builtin/process"
)

// What a command is doing: it decides what a first signal does.
type Activity int32

const (
	Idle    Activity = iota // a first signal cancels the command
	Running                 // a run's use case runs: a first SIGINT drains the run
	Serving                 // the server runs: a first SIGINT or SIGTERM drains it
)

// Shared by the commands, which set the activity, and the process's signal handler, which reads it and
// kills the step process groups before the process ends. A nil *ProcessState is valid: Idle, with step
// groups of its own.
type ProcessState struct {
	activity atomic.Int32
	groups   process.Groups
}

func (s *ProcessState) Activity() Activity {
	if s == nil {
		return Idle
	}
	return Activity(s.activity.Load())
}

func (s *ProcessState) StepGroups() *process.Groups {
	if s == nil {
		return new(process.Groups)
	}
	return &s.groups
}

func (s *ProcessState) KillStepGroups() {
	if s != nil {
		s.groups.Kill()
	}
}

func (s *ProcessState) setActivity(a Activity) {
	s.activity.Store(int32(a))
}

type options struct {
	drain *drain
}

type Option func(*options)

// A run or the server drains once drainRequested closes; the commands publish their Activity in
// state, when it is not nil.
func WithDrain(drainRequested <-chan struct{}, state *ProcessState) Option {
	return func(o *options) { o.drain = &drain{drainRequested: drainRequested, state: state} }
}

func newOptions(opts []Option) options {
	var o options
	for _, opt := range opts {
		opt(&o)
	}
	return o
}
