package service

import "github.com/raitonbl/sauron/cli/pkg/event"

type ExecutionPlan struct {
	// ID is the run's id; empty, the run makes a ULID.
	ID   string
	Name string
	Path string
	// ReportDir is where the run's report is written: absent, it is made; not empty, the run
	// is refused. Empty writes no report.
	ReportDir string
	// Events is the bus the run publishes on; nil, the runner makes one. The runner closes the
	// bus it published on.
	Events *event.Bus[Event]
	// Drain, once closed, admits no further scenario and lets the running ones finish. Nil
	// never drains.
	Drain <-chan struct{}
}

type PlannedFeature struct {
	ID          string
	Name        string
	Description string
	Source      Source
}

type PlannedScenario struct {
	// Scenario's Id is the scenario's ULID.
	Scenario  Scenario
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
func (p PlannedScenario) StepText(index int) string {
	if p.Scenario.Pickle == nil || index < 0 || index >= len(p.Scenario.Steps) {
		return ""
	}
	text := p.Scenario.Steps[index].Text
	if index < len(p.Keywords) && p.Keywords[index] != "" {
		text = p.Keywords[index] + " " + text
	}
	return text
}

func (p PlannedScenario) plannedSteps() []StepState {
	if p.Scenario.Pickle == nil || len(p.Scenario.Steps) == 0 {
		return nil
	}
	steps := make([]StepState, len(p.Scenario.Steps))
	for i, step := range p.Scenario.Steps {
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
