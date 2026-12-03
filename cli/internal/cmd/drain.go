package cmd

import "github.com/raitonbl/sauron/cli/pkg/procgroup"

// The default drain never drains: its channel is nil.
type drain struct {
	drainRequested <-chan struct{}
	state          *ProcessState
}

// Publishes a until run returns, then Idle; run receives the drain channel, nil when nothing can drain.
func (d *drain) withActivity(a Activity, run func(stop <-chan struct{}) error) error {
	d.state.setActivity(a)
	defer d.state.setActivity(Idle)
	return run(d.drainRequested)
}

func (d *drain) stepGroups() *procgroup.Registry {
	return d.state.StepGroups()
}
