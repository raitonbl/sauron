package cmd

import (
	"sync/atomic"

	"go.uber.org/fx"

	projectservice "github.com/raitonbl/sauron/cli/internal/project/service"
	"github.com/raitonbl/sauron/cli/pkg/procgroup"
)

// What a command is doing: it decides what a first signal does.
type Activity int32

const (
	Idle    Activity = iota // a first signal cancels the command
	Running                 // a run's use case runs: a first SIGINT drains the run
	Serving                 // the server runs: a first SIGINT or SIGTERM drains it
)

// Shared by the commands, which set the activity, and the process's signal handler, which reads it and
// kills the step process groups before the process ends.
type ProcessState struct {
	activity atomic.Int32
	groups   procgroup.Registry
}

func (s *ProcessState) Activity() Activity {
	return Activity(s.activity.Load())
}

func (s *ProcessState) StepGroups() *procgroup.Registry {
	return &s.groups
}

func (s *ProcessState) KillStepGroups() {
	s.groups.KillAll()
}

func (s *ProcessState) setActivity(a Activity) {
	s.activity.Store(int32(a))
}

type options struct {
	drain *drain
	// The server's browser opener; nil opens the system's.
	openBrowser func(url string) error
	openLocal   openLocalFunc
	openGit     openGitFunc
	// Added to the run command's graph, after its own options.
	runGraph []fx.Option
}

type Option func(*options)

// A run or the server drains once drainRequested closes; the commands publish their Activity in state.
func WithDrain(drainRequested <-chan struct{}, state *ProcessState) Option {
	return func(o *options) { o.drain = &drain{drainRequested: drainRequested, state: state} }
}

func newOptions(opts []Option) options {
	o := options{drain: &drain{state: new(ProcessState)}, openLocal: projectservice.OpenLocal, openGit: projectservice.OpenGit}
	for _, opt := range opts {
		opt(&o)
	}
	return o
}
