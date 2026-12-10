package model

type Feature struct {
	ID          string
	Name        string
	Description string
	// The preset its own tag names. Left out of a kept execution's record when empty.
	Preset string `json:",omitempty"`
	Source FeatureSource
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
