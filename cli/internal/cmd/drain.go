package cmd

import "github.com/raitonbl/sauron/cli/internal/integration/builtin/process"

// drain is WithDrain's, shared by every command New builds; nil is "no drain".
type drain struct {
	closed <-chan struct{}
	state  *State
}

// whileRunning publishes a until run returns, then Idle, and hands run the drain channel. Without
// a drain, run gets a nil channel and never drains.
func (d *drain) whileRunning(a Activity, run func(stop <-chan struct{}) error) error {
	if d == nil {
		return run(nil)
	}
	if d.state != nil {
		d.state.store(a)
		defer d.state.store(Idle)
	}
	return run(d.closed)
}

// groups is the State's, so the process kills the steps of every graph built with it; without a
// State, a fresh value.
func (d *drain) groups() *process.Groups {
	var s *State
	if d != nil {
		s = d.state
	}
	return s.Groups()
}
