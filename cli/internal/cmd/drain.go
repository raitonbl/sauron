package cmd

import "github.com/raitonbl/sauron/cli/internal/integration/builtin/process"

// A nil *drain is valid: the command never drains.
type drain struct {
	drainRequested <-chan struct{}
	state          *ProcessState
}

// Publishes a until run returns, then Idle; run receives the drain channel, nil when there is no
// drain.
func (d *drain) withActivity(a Activity, run func(stop <-chan struct{}) error) error {
	if d == nil {
		return run(nil)
	}
	if d.state != nil {
		d.state.setActivity(a)
		defer d.state.setActivity(Idle)
	}
	return run(d.drainRequested)
}

func (d *drain) stepGroups() *process.Groups {
	var s *ProcessState
	if d != nil {
		s = d.state
	}
	return s.StepGroups()
}
