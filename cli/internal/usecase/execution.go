package usecase

import (
	"path/filepath"
	"time"

	"github.com/raitonbl/sauron/cli/internal/service"
)

// An alias so that rest names it without importing service.
type ExecutionState = service.ExecutionState

type Execution struct {
	ID                 string                 `json:"id"`
	Name               string                 `json:"name"`
	Path               string                 `json:"path"`
	Collection         string                 `json:"collection"`
	Parameters         map[string]string      `json:"parameters,omitempty"`
	MaximumConcurrency int                    `json:"maximumConcurrency"`
	Tags               []string               `json:"tags"`
	Description        string                 `json:"description,omitempty"`
	ReportDirectory    string                 `json:"reportDirectory"`
	State              service.ExecutionState `json:"state"`
	Error              string                 `json:"error,omitempty"`
	CreationDate       time.Time              `json:"creationDate"`
	StartDate          time.Time              `json:"startDate,omitzero"`
	CompletionDate     time.Time              `json:"completionDate,omitzero"`
	ScenarioCount      service.ScenarioCount  `json:"scenarioCount"`
	// The last event this copy reflects.
	EventID string `json:"-"`
}

type Feature struct {
	ID             string                `json:"id"`
	Name           string                `json:"name,omitempty"`
	Description    string                `json:"description,omitempty"`
	Path           string                `json:"path"`
	State          service.State         `json:"state"`
	StartDate      time.Time             `json:"startDate,omitzero"`
	CompletionDate time.Time             `json:"completionDate,omitzero"`
	ScenarioCount  service.ScenarioCount `json:"scenarioCount"`
}

type Scenario struct {
	ID             string                `json:"id"`
	FeatureID      string                `json:"featureId"`
	Name           string                `json:"name"`
	Tag            []string              `json:"tag,omitempty"`
	Line           int64                 `json:"line"`
	ExecutionGroup string                `json:"executionGroup,omitempty"`
	State          service.State         `json:"state"`
	Reason         service.OutcomeReason `json:"reason,omitempty"`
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
	State     service.State `json:"state,omitempty"`
	StartDate time.Time     `json:"startDate,omitzero"`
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

// The collection is the path's last element: create resolves it as the work directory joined with the name.
func executionOf(s service.ExecutionSnapshot) Execution {
	var collection string
	if s.Path != "" {
		collection = filepath.Base(s.Path)
	}
	// Never nil, so that the events' encoding writes [], as the API's does.
	tags := append([]string{}, s.Tags...)
	return Execution{
		ID:                 s.ID,
		Name:               s.Name,
		Path:               s.Path,
		Collection:         collection,
		Parameters:         s.Parameters,
		MaximumConcurrency: s.MaximumConcurrency,
		Tags:               tags,
		Description:        s.Description,
		ReportDirectory:    s.ReportDirectory,
		State:              s.State,
		Error:              s.Error,
		CreationDate:       s.CreationDate,
		StartDate:          s.StartDate,
		CompletionDate:     s.CompletionDate,
		ScenarioCount:      s.Count,
		EventID:            s.EventID,
	}
}

func featureOf(f *service.FeatureState) Feature {
	if f == nil {
		return Feature{}
	}
	return Feature{
		ID:             f.ID,
		Name:           f.Name,
		Description:    f.Description,
		Path:           f.Source.DisplayPath(),
		State:          f.State,
		StartDate:      utc(f.StartDate),
		CompletionDate: utc(f.CompletionDate),
		ScenarioCount:  f.Count,
	}
}

func listedScenarioOf(s *service.ScenarioState) Scenario {
	out := Scenario{
		FeatureID:         s.FeatureID,
		Line:              s.Pickle.Line(),
		ExecutionGroup:    s.Group,
		State:             s.State,
		Reason:            s.Reason,
		Error:             errorText(s.Err),
		PendingDate:       utc(s.PendingDate),
		StartDate:         utc(s.StartDate),
		CompletionDate:    utc(s.CompletionDate),
		StepCount:         len(s.Steps),
		FinishedStepCount: s.FinishedStepCount(),
		CurrentStep:       currentStepOf(s),
		Tag:               s.Tags(),
	}
	if s.Pickle.Pickle != nil {
		out.ID, out.Name = s.Pickle.Id, s.Pickle.Name
	}
	return out
}

func fullScenarioOf(s *service.ScenarioState) Scenario {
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

func currentStepOf(s *service.ScenarioState) *CurrentStep {
	i := s.RunningStepIndex()
	if i < 0 {
		return nil
	}
	return &CurrentStep{Index: i, Keyword: s.Steps[i].Keyword, Text: s.Steps[i].Text}
}

func stepOf(s service.StepState) Step {
	out := Step{
		Index:     s.Index,
		Keyword:   s.Keyword,
		Text:      s.Text,
		State:     s.State,
		StartDate: utc(s.StartDate),
		Error:     errorText(s.Err),
		Expected:  s.Expected,
		Actual:    s.Actual,
	}
	if s.Progress != nil {
		out.Progress = &StepProgress{Message: s.Progress.Message, Attempt: s.Progress.Attempt}
	}
	if s.State != "" && s.State != service.StateRunning && s.State != service.StateSkipped {
		ms := s.Duration.Milliseconds()
		out.DurationMillis = &ms
	}
	return out
}

// Nil when no engine activity is known.
func engineOf(a service.EngineActivity) *Engine {
	if a.Branch == "" && a.Commit == "" && a.MergeRequestID == 0 && a.GitEvent == "" && len(a.Workflows) == 0 {
		return nil
	}
	out := &Engine{Branch: a.Branch, Commit: a.Commit, CommitMessage: a.CommitMessage, CommitURL: a.CommitURL, GitEvent: a.GitEvent, GitEventDate: utc(a.GitEventAt)}
	if a.MergeRequestID != 0 {
		out.MergeRequest = &MergeRequest{ID: a.MergeRequestID, URL: a.MergeRequestURL}
	}
	for _, w := range a.Workflows {
		out.Workflow = append(out.Workflow, Workflow{ID: w.ID, URL: w.URL})
	}
	return out
}

func errorText(err error) string {
	if err == nil {
		return ""
	}
	return err.Error()
}
