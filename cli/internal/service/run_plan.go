package service

import "github.com/raitonbl/sauron/cli/pkg/event"

type RunPlan struct {
	// ID is the run's id.
	ID   string
	Name string
	Path string
	// ReportDirectory is where the run's report is written: absent, it is made; not empty, the run
	// is refused. Empty writes no report.
	ReportDirectory string
	// Events is the bus the run publishes on; the runner closes it once it has published its end.
	Events *event.Bus[Event]
	// Drain, once closed, admits no further scenario and lets the running ones finish. Nil
	// never drains.
	Drain <-chan struct{}
	// Parameters and MaximumConcurrency are the execution's: a graph that runs the plan runs under them.
	Parameters         map[string]string
	MaximumConcurrency int
}

type Feature struct {
	ID          string
	Name        string
	Description string
	Source      Source
}

type Scenario struct {
	// Pickle's Id is the scenario's ULID.
	Pickle    Pickle
	FeatureID string
	Group     string
	// Keywords are its steps' keywords as written, in order.
	Keywords []string
	// Lines are its steps' lines, in order.
	Lines []int64
	// Directory is its folder in the report, relative to the report directory, '/' separated.
	Directory string
}

// StepText is the step at index with its keyword as written, "" when it has no such step.
func (p Scenario) StepText(index int) string {
	if p.Pickle.Pickle == nil || index < 0 || index >= len(p.Pickle.Steps) {
		return ""
	}
	text := p.Pickle.Steps[index].Text
	if index < len(p.Keywords) && p.Keywords[index] != "" {
		text = p.Keywords[index] + " " + text
	}
	return text
}

func (p Scenario) plannedSteps() []StepState {
	if p.Pickle.Pickle == nil || len(p.Pickle.Steps) == 0 {
		return nil
	}
	steps := make([]StepState, len(p.Pickle.Steps))
	for i, step := range p.Pickle.Steps {
		steps[i] = StepState{Index: i, Text: step.Text}
		if i < len(p.Lines) {
			steps[i].Line = p.Lines[i]
		}
		if i < len(p.Keywords) {
			steps[i].Keyword = p.Keywords[i]
		}
	}
	return steps
}
