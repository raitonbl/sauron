package service

import "github.com/raitonbl/sauron/cli/pkg/event"

type RunPlan struct {
	ID   string
	Name string
	Path string
	// When set, Path is read only through this directory, opened for the whole run; "" reads Path as it is.
	WorkDirectory string
	// An absent ReportDirectory is created and a non-empty one refuses the run; "" writes no report.
	ReportDirectory string
	// The bus the run publishes on; the runner closes it once it has published its end.
	Events *event.Bus[Event]
	// Closing Drain admits no further scenario and lets the running ones finish; nil never drains.
	Drain <-chan struct{}
	// With MaximumConcurrency, configures the graph that runs the plan; the Runner reads both from its configuration.
	Parameters         map[string]string
	MaximumConcurrency int
}

type Feature struct {
	ID          string
	Name        string
	Description string
	Source      FeatureSource
}

type Scenario struct {
	// Its Id is the scenario's ULID.
	Pickle    SourcedPickle
	FeatureID string
	Group     string
	// As written, in step order.
	StepKeywords []string
	StepLines    []int64
	// Its folder in the report, relative to the report directory, '/' separated.
	Directory string
}

// The step at index with its keyword as written, "" when it has no such step.
func (s Scenario) StepText(index int) string {
	if s.Pickle.Pickle == nil || index < 0 || index >= len(s.Pickle.Steps) {
		return ""
	}
	text := s.Pickle.Steps[index].Text
	if index < len(s.StepKeywords) && s.StepKeywords[index] != "" {
		text = s.StepKeywords[index] + " " + text
	}
	return text
}

func (s Scenario) plannedSteps() []StepState {
	if s.Pickle.Pickle == nil || len(s.Pickle.Steps) == 0 {
		return nil
	}
	steps := make([]StepState, len(s.Pickle.Steps))
	for i, step := range s.Pickle.Steps {
		steps[i] = StepState{Index: i, Text: step.Text}
		if i < len(s.StepLines) {
			steps[i].Line = s.StepLines[i]
		}
		if i < len(s.StepKeywords) {
			steps[i].Keyword = s.StepKeywords[i]
		}
	}
	return steps
}
