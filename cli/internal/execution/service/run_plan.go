package service

import (
	"github.com/raitonbl/sauron/cli/internal/execution/model"
	"github.com/raitonbl/sauron/cli/pkg/event"
)

type RunPlan struct {
	ID   string
	Name string
	Path string
	// When set, Path is read only through this directory, opened for the whole run; "" reads Path as it is.
	// shortcut: removed once Source replaces it.
	WorkDirectory string
	// What the run reads; the runner never closes it.
	Source *ProjectSource
	// The scenarios to run, nil for every one.
	Selection model.Selection
	// An absent ReportDirectory is created and a non-empty one refuses the run; "" writes no report.
	ReportDirectory string
	// The bus the run publishes on; the runner closes it once it has published its end.
	Events *event.Bus[model.Event]
	// Closing Drain admits no further scenario and lets the running ones finish; nil never drains.
	Drain <-chan struct{}
	// With MaximumConcurrency, configures the graph that runs the plan; the Runner reads both from its configuration.
	Parameters         map[string]string
	MaximumConcurrency int
}
