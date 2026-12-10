package usecase

import (
	"time"

	"github.com/raitonbl/sauron/cli/internal/execution/model"
	"github.com/raitonbl/sauron/cli/internal/execution/service"
)

// An alias so that rest names it without importing service.
type ExecutionState = model.ExecutionState

type Execution struct {
	ID      string `json:"id"`
	Name    string `json:"name"`
	Path    string `json:"path"`
	Project string `json:"project"`
	Commit  string `json:"commit,omitempty"`
	Ref     string `json:"ref,omitempty"`
	// The selection as given; empty runs every scenario.
	Scenario []string `json:"scenario"`
	// Absent for an execution kept before they were counted.
	NumberOfFeatures          int               `json:"numberOfFeatures,omitzero"`
	NumberOfSelectedScenarios int               `json:"numberOfSelectedScenarios,omitzero"`
	Parameters                map[string]string `json:"parameters,omitempty"`
	// By preset name, the values the scenarios tagged with it read; Parameters are the others'.
	PresetParameters   map[string]map[string]string `json:"presetParameters,omitempty"`
	MaximumConcurrency int                          `json:"maximumConcurrency"`
	Tags               []string                     `json:"tags"`
	Description        string                       `json:"description,omitempty"`
	ReportDirectory    string                       `json:"reportDirectory"`
	State              model.ExecutionState         `json:"state"`
	Error              string                       `json:"error,omitempty"`
	ErrorCode          model.ExecutionErrorCode     `json:"errorCode,omitempty"`
	CreationDate       time.Time                    `json:"creationDate"`
	StartDate          time.Time                    `json:"startDate,omitzero"`
	CompletionDate     time.Time                    `json:"completionDate,omitzero"`
	ScenarioCount      model.ScenarioCount          `json:"scenarioCount"`
	// The last event this copy reflects.
	EventID string `json:"-"`
}

type Feature struct {
	ID          string `json:"id"`
	Name        string `json:"name,omitempty"`
	Description string `json:"description,omitempty"`
	Path        string `json:"path"`
	// The preset the feature's own tag names.
	Preset         string              `json:"preset,omitempty"`
	State          model.State         `json:"state"`
	StartDate      time.Time           `json:"startDate,omitzero"`
	CompletionDate time.Time           `json:"completionDate,omitzero"`
	ScenarioCount  model.ScenarioCount `json:"scenarioCount"`
}

type Scenario struct {
	ID             string   `json:"id"`
	FeatureID      string   `json:"featureId"`
	Name           string   `json:"name"`
	Tag            []string `json:"tag,omitempty"`
	Line           int64    `json:"line"`
	ExecutionGroup string   `json:"executionGroup,omitempty"`
	// The preset its nearest preset tag names.
	Preset string              `json:"preset,omitempty"`
	State  model.State         `json:"state"`
	Reason model.OutcomeReason `json:"reason,omitempty"`
	// An error no step holds.
	Error             string       `json:"error,omitempty"`
	PendingDate       time.Time    `json:"pendingDate,omitzero"`
	StartDate         time.Time    `json:"startDate,omitzero"`
	CompletionDate    time.Time    `json:"completionDate,omitzero"`
	StepCount         int          `json:"stepCount"`
	FinishedStepCount int          `json:"finishedStepCount"`
	CurrentStep       *CurrentStep `json:"currentStep,omitempty"`
	// Full form only, as is Step.
	Engine  *Engine `json:"engine,omitzero"`
	Step    []Step  `json:"step,omitempty"`
	EventID string  `json:"-"`
}

type CurrentStep struct {
	Index   int    `json:"index"`
	Keyword string `json:"keyword"`
	Text    string `json:"text"`
}

type Step struct {
	Index   int    `json:"index"`
	Keyword string `json:"keyword"`
	Text    string `json:"text"`
	// Absent until it started.
	State     model.State `json:"state,omitempty"`
	StartDate time.Time   `json:"startDate,omitzero"`
	// nil until it finished, and for a skipped step.
	DurationMillis *int64 `json:"duration,omitempty"`
	Error          string `json:"error,omitempty"`
	// Set when the step failed on a mismatch.
	Expected string `json:"expected,omitempty"`
	Actual   string `json:"actual,omitempty"`
	// Only while it runs and waits on an outside service.
	Progress *StepProgress `json:"progress,omitempty"`
}

type StepProgress struct {
	Message string `json:"message"`
	Attempt int    `json:"attempt"`
}

type Engine struct {
	Branch string `json:"branch,omitempty"`
	Commit string `json:"commit,omitempty"`
	// Only for the commit Sauron made: its message's first line and its page on the host.
	CommitMessage string        `json:"commitMessage,omitempty"`
	CommitURL     string        `json:"commitUrl,omitempty"`
	MergeRequest  *MergeRequest `json:"mergeRequest,omitempty"`
	GitEvent      string        `json:"gitEvent,omitempty"`
	GitEventDate  time.Time     `json:"gitEventDate,omitzero"`
	Workflow      []Workflow    `json:"workflow,omitempty"`
}

type MergeRequest struct {
	ID  int64  `json:"id"`
	URL string `json:"url,omitempty"`
}

type Workflow struct {
	ID  string `json:"id"`
	URL string `json:"url,omitempty"`
}

// Exported so console builds the same result.
func NewExecution(s model.ExecutionSnapshot) Execution {
	// Never nil, so that the events' encoding writes [], as the API's does.
	tags := append([]string{}, s.Tags...)
	return Execution{
		ID:                        s.ID,
		Name:                      s.Name,
		Path:                      s.Path,
		Project:                   s.Project,
		Commit:                    s.Commit,
		Ref:                       s.Ref,
		Scenario:                  append([]string{}, s.Scenarios...),
		NumberOfFeatures:          s.NumberOfFeatures,
		NumberOfSelectedScenarios: s.NumberOfSelectedScenarios,
		Parameters:                s.Parameters,
		PresetParameters:          s.PresetParameters,
		MaximumConcurrency:        s.MaximumConcurrency,
		Tags:                      tags,
		Description:               s.Description,
		ReportDirectory:           s.ReportDirectory,
		State:                     s.State,
		Error:                     s.Error,
		ErrorCode:                 s.ErrorCode,
		CreationDate:              s.CreationDate,
		StartDate:                 s.StartDate,
		CompletionDate:            s.CompletionDate,
		ScenarioCount:             s.Count,
		EventID:                   s.EventID,
	}
}

func featureOf(f *model.FeatureState) Feature {
	if f == nil {
		return Feature{}
	}
	return Feature{
		ID:             f.ID,
		Name:           f.Name,
		Description:    f.Description,
		Path:           f.Source.Name(),
		Preset:         f.Preset,
		State:          f.State,
		StartDate:      f.StartDate.UTC(),
		CompletionDate: f.CompletionDate.UTC(),
		ScenarioCount:  f.Count,
	}
}

func listedScenarioOf(s *model.ScenarioState) Scenario {
	out := Scenario{
		FeatureID:         s.FeatureID,
		Line:              s.Pickle.Line(),
		ExecutionGroup:    s.Group,
		State:             s.State,
		Reason:            s.Reason,
		Error:             model.ErrorText(s.Err),
		PendingDate:       s.PendingDate.UTC(),
		StartDate:         s.StartDate.UTC(),
		CompletionDate:    s.CompletionDate.UTC(),
		StepCount:         len(s.Steps),
		FinishedStepCount: s.FinishedStepCount(),
		CurrentStep:       currentStepOf(s),
		Tag:               s.Tags(),
	}
	if s.Pickle.Pickle != nil {
		out.ID, out.Name, out.Preset = s.Pickle.Id, s.Pickle.Name, service.PresetOf(s.Pickle.Pickle)
	}
	return out
}

func fullScenarioOf(s *model.ScenarioState) Scenario {
	out := listedScenarioOf(s)
	out.Engine = engineOf(s.Activity)
	if len(s.Steps) > 0 {
		out.Step = make([]Step, len(s.Steps))
		for i, step := range s.Steps {
			out.Step[i] = stepOf(step)
		}
	}
	return out
}

func currentStepOf(s *model.ScenarioState) *CurrentStep {
	i := s.RunningStepIndex()
	if i < 0 {
		return nil
	}
	return &CurrentStep{Index: i, Keyword: s.Steps[i].Keyword, Text: s.Steps[i].Text}
}

func stepOf(s model.StepState) Step {
	out := Step{
		Index:     s.Index,
		Keyword:   s.Keyword,
		Text:      s.Text,
		State:     s.State,
		StartDate: s.StartDate.UTC(),
		Error:     model.ErrorText(s.Err),
		Expected:  s.Expected,
		Actual:    s.Actual,
	}
	if s.Progress != nil {
		out.Progress = &StepProgress{Message: s.Progress.Message, Attempt: s.Progress.Attempt}
	}
	if s.Ran() {
		ms := s.Duration.Milliseconds()
		out.DurationMillis = &ms
	}
	return out
}

// Nil when no engine activity is known.
func engineOf(a model.EngineActivity) *Engine {
	if a.IsZero() {
		return nil
	}
	out := &Engine{Branch: a.Branch, Commit: a.Commit, CommitMessage: a.CommitMessage, CommitURL: a.CommitURL, GitEvent: a.GitEvent, GitEventDate: a.GitEventAt.UTC()}
	if a.MergeRequestID != 0 {
		out.MergeRequest = &MergeRequest{ID: a.MergeRequestID, URL: a.MergeRequestURL}
	}
	for _, w := range a.Workflows {
		out.Workflow = append(out.Workflow, Workflow{ID: w.ID, URL: w.URL})
	}
	return out
}
