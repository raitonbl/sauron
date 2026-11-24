package service

import messages "github.com/cucumber/messages/go/v34"

// GroupTagPrefix starts the tag that puts a scenario in a group: @sauron_group_<name>.
const GroupTagPrefix = "@sauron_group_"

type Source struct {
	Path string
	// Book is empty for a feature file given directly.
	Book string
}

type Feature struct {
	Source   Source
	Contents []byte
	Pickles  []*messages.Pickle
	// Groups is the group of each grouped pickle, by pickle id.
	Groups map[string]string
}

// GroupOf is "" for a pickle in no group.
func (f Feature) GroupOf(p *messages.Pickle) string {
	return f.Groups[p.Id]
}

type Scenario struct {
	Source Source
	*messages.Pickle
}

func (s Scenario) Line() int64 {
	if s.Pickle == nil || s.Location == nil {
		return 0
	}
	return s.Location.Line
}

type ExecutionPlan struct {
	LogDir string
	Path   string
}

type ExecutionResult struct {
	Features []FeatureResult
}

func (r *ExecutionResult) Passed() bool {
	for _, u := range r.Features {
		if !u.Passed() {
			return false
		}
	}
	return true
}

type FeatureResult struct {
	Source    Source
	Scenarios []ScenarioResult
}

func (u FeatureResult) Passed() bool {
	for _, s := range u.Scenarios {
		if s.Outcome != OutcomePassed {
			return false
		}
	}
	return true
}

type ScenarioResult struct {
	Scenario Scenario
	Outcome  Outcome
	Err      error
}

type Outcome int

const (
	OutcomePassed Outcome = iota + 1
	OutcomeFailed
	OutcomeErrored
	OutcomeSkipped
)

func (o Outcome) String() string {
	switch o {
	case OutcomePassed:
		return "passed"
	case OutcomeFailed:
		return "failed"
	case OutcomeErrored:
		return "errored"
	case OutcomeSkipped:
		return "skipped"
	default:
		return "unknown"
	}
}
