package usecase

import (
	"maps"
	"time"
	"unicode/utf8"

	"github.com/raitonbl/sauron/cli/internal/service"
)

// maxErrorBytes bounds an error kept in memory: a step's, a scenario's, an execution's.
const maxErrorBytes = 8 << 10

// ExecutionState is an alias so that rest names it without importing service.
type ExecutionState = service.State

func finished(s service.State) bool {
	switch s {
	case service.StatePassed, service.StateFailed, service.StateErrored, service.StateCancelled:
		return true
	}
	return false
}

type Execution struct {
	ID                 string                `json:"id"`
	Name               string                `json:"name"`
	Path               string                `json:"path"`
	Parameters         map[string]string     `json:"parameters,omitempty"`
	MaximumConcurrency int                   `json:"maximumConcurrency"`
	ReportDirectory    string                `json:"reportDirectory"`
	State              service.State         `json:"state"`
	Error              string                `json:"error,omitempty"`
	CreationDate       time.Time             `json:"creationDate"`
	StartDate          time.Time             `json:"startDate,omitzero"`
	CompletionDate     time.Time             `json:"completionDate,omitzero"`
	ScenarioCount      service.ScenarioCount `json:"scenarioCount"`
	// EventID is the last event this copy reflects.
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
	// Error is an error no step holds.
	Error             string       `json:"error,omitempty"`
	WaitingDate       time.Time    `json:"waitingDate,omitzero"`
	StartDate         time.Time    `json:"startDate,omitzero"`
	CompletionDate    time.Time    `json:"completionDate,omitzero"`
	StepCount         int          `json:"stepCount"`
	FinishedStepCount int          `json:"finishedStepCount"`
	CurrentStep       *CurrentStep `json:"currentStep,omitempty"`
	// Engine and Step are the full form's only.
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
	// State is absent until it started.
	State     service.State `json:"state,omitempty"`
	StartDate time.Time     `json:"startDate,omitzero"`
	// Duration is in milliseconds; nil until it finished, and for a skipped step.
	Duration *int64 `json:"duration,omitempty"`
	Error    string `json:"error,omitempty"`
}

type Engine struct {
	Branch       string        `json:"branch,omitempty"`
	Commit       string        `json:"commit,omitempty"`
	MergeRequest *MergeRequest `json:"mergeRequest,omitempty"`
	GitEvent     string        `json:"gitEvent,omitempty"`
	GitEventDate time.Time     `json:"gitEventDate,omitzero"`
	Workflow     []Workflow    `json:"workflow,omitempty"`
}

type MergeRequest struct {
	ID  int64  `json:"id"`
	URL string `json:"url,omitempty"`
}

type Workflow struct {
	ID  string `json:"id"`
	URL string `json:"url,omitempty"`
}

// Page is every list result: Items after offset and limit, Total before them.
type Page[T any] struct {
	Items   []T
	Total   int
	EventID string
}

// PageRequest is every list request's paging: limit 0 is all.
type PageRequest struct{ Offset, Limit int }

func newPage[T any](all []T, req PageRequest, eventID string) *Page[T] {
	return &Page[T]{Items: paginate(all, req.Offset, req.Limit), Total: len(all), EventID: eventID}
}

// paginate copies the page: limit 0 is all; an offset past the end is empty, never nil.
func paginate[T any](items []T, offset, limit int) []T {
	start := min(max(offset, 0), len(items))
	end := len(items)
	if limit > 0 {
		end = min(start+limit, end)
	}
	out := make([]T, end-start)
	copy(out, items[start:end])
	return out
}

func featureOf(f *service.FeatureState) Feature {
	if f == nil {
		return Feature{}
	}
	return Feature{
		ID:             f.ID,
		Name:           f.Name,
		Description:    f.Description,
		Path:           f.Source.RelativePath(),
		State:          f.State,
		StartDate:      utc(f.StartDate),
		CompletionDate: utc(f.CompletionDate),
		ScenarioCount:  f.Count,
	}
}

// scenarioOf's list form (full false) has no Step and no Engine.
func scenarioOf(s *service.ScenarioState, full bool) Scenario {
	out := Scenario{
		FeatureID:         s.FeatureID,
		Line:              s.Scenario.Line(),
		ExecutionGroup:    s.Group,
		State:             s.State,
		Reason:            s.Reason,
		Error:             errorText(s.Err),
		WaitingDate:       utc(s.WaitingDate),
		StartDate:         utc(s.StartDate),
		CompletionDate:    utc(s.CompletionDate),
		StepCount:         len(s.Steps),
		FinishedStepCount: s.FinishedStepCount(),
		CurrentStep:       currentStepOf(s),
		Tag:               s.Tags(),
	}
	if s.Scenario.Pickle != nil {
		out.ID, out.Name = s.Scenario.Id, s.Scenario.Name
	}
	if !full {
		return out
	}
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
	i := s.CurrentStep()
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
	}
	if s.State != "" && s.State != service.StateRunning && s.State != service.StateSkipped {
		ms := s.Duration.Milliseconds()
		out.Duration = &ms
	}
	return out
}

// engineOf is nil when no engine activity is known.
func engineOf(a service.EngineActivity) *Engine {
	if a.Branch == "" && a.Commit == "" && a.MergeRequestID == 0 && a.GitEvent == "" && len(a.Workflows) == 0 {
		return nil
	}
	out := &Engine{Branch: a.Branch, Commit: a.Commit, GitEvent: a.GitEvent, GitEventDate: utc(a.GitEventAt)}
	if a.MergeRequestID != 0 {
		out.MergeRequest = &MergeRequest{ID: a.MergeRequestID, URL: a.MergeRequestURL}
	}
	for _, w := range a.Workflows {
		out.Workflow = append(out.Workflow, Workflow{ID: w.ID, URL: w.URL})
	}
	return out
}

func (e Execution) clone() Execution {
	e.Parameters = maps.Clone(e.Parameters)
	return e
}

func utc(t time.Time) time.Time {
	if t.IsZero() {
		return t
	}
	return t.UTC()
}

func errorText(err error) string {
	if err == nil {
		return ""
	}
	return err.Error()
}

// cut shortens s to at most n bytes, on a character boundary.
func cut(s string, n int) string {
	if len(s) <= n {
		return s
	}
	i := n
	for i > 0 && !utf8.RuneStart(s[i]) {
		i--
	}
	return s[:i]
}
