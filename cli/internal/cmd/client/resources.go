package client

import (
	"context"
	"encoding/json/jsontext"
	"encoding/json/v2"
	"fmt"
	"net/http"
	"net/url"
	"time"
)

// One item of a list as the API sent it, and decoded: a command prints Raw for -o json|yaml and reads Value for a
// table.
type Item[T any] struct {
	Raw   jsontext.Value
	Value T
}

// The API's Project, as GET /project lists it and GET /project/{name} answers it.
type Project struct {
	Name                      string     `json:"name"`
	Kind                      string     `json:"kind"`
	Path                      string     `json:"path"`
	Description               string     `json:"description,omitempty"`
	Tags                      []string   `json:"tags"`
	NumberOfFeatures          int        `json:"numberOfFeatures"`
	URI                       string     `json:"uri,omitempty"`
	Ref                       string     `json:"ref,omitempty"`
	SubPath                   string     `json:"subPath,omitempty"`
	AddedAt                   *time.Time `json:"addedAt,omitempty"`
	NumberOfExecutions        int        `json:"numberOfExecutions,omitempty"`
	NumberOfRunningExecutions int        `json:"numberOfRunningExecutions,omitempty"`
	LatestExecution           *Execution `json:"latestExecution,omitempty"`
}

// The API's Execution.
type Execution struct {
	ID                        string                       `json:"id"`
	Name                      string                       `json:"name"`
	Path                      string                       `json:"path"`
	Project                   string                       `json:"project"`
	Commit                    string                       `json:"commit,omitempty"`
	Ref                       string                       `json:"ref,omitempty"`
	Scenario                  []string                     `json:"scenario"`
	NumberOfFeatures          int                          `json:"numberOfFeatures,omitempty"`
	NumberOfSelectedScenarios int                          `json:"numberOfSelectedScenarios,omitempty"`
	Parameters                map[string]string            `json:"parameters,omitempty"`
	PresetParameters          map[string]map[string]string `json:"presetParameters,omitempty"`
	MaximumConcurrency        int                          `json:"maximumConcurrency"`
	Tags                      []string                     `json:"tags"`
	Description               string                       `json:"description,omitempty"`
	ReportDirectory           string                       `json:"reportDirectory"`
	State                     string                       `json:"state"`
	Error                     string                       `json:"error,omitempty"`
	ErrorCode                 string                       `json:"errorCode,omitempty"`
	CreationDate              time.Time                    `json:"creationDate"`
	StartDate                 *time.Time                   `json:"startDate,omitempty"`
	CompletionDate            *time.Time                   `json:"completionDate,omitempty"`
	ScenarioCount             map[string]int               `json:"scenarioCount"`
}

// The API's Feature.
type Feature struct {
	ID             string         `json:"id"`
	Name           string         `json:"name,omitempty"`
	Description    string         `json:"description,omitempty"`
	Path           string         `json:"path"`
	Preset         string         `json:"preset,omitempty"`
	State          string         `json:"state"`
	StartDate      *time.Time     `json:"startDate,omitempty"`
	CompletionDate *time.Time     `json:"completionDate,omitempty"`
	ScenarioCount  map[string]int `json:"scenarioCount"`
}

// The API's Scenario; Step is filled by GET /execution/{id}/scenario/{sid} only.
type Scenario struct {
	ID                string       `json:"id"`
	FeatureID         string       `json:"featureId"`
	Name              string       `json:"name"`
	Tag               []string     `json:"tag,omitempty"`
	Line              int          `json:"line"`
	ExecutionGroup    string       `json:"executionGroup,omitempty"`
	Preset            string       `json:"preset,omitempty"`
	State             string       `json:"state"`
	Reason            string       `json:"reason,omitempty"`
	Error             string       `json:"error,omitempty"`
	StartDate         *time.Time   `json:"startDate,omitempty"`
	CompletionDate    *time.Time   `json:"completionDate,omitempty"`
	StepCount         int          `json:"stepCount"`
	FinishedStepCount int          `json:"finishedStepCount"`
	CurrentStep       *CurrentStep `json:"currentStep,omitempty"`
	Step              []Step       `json:"step,omitempty"`
}

// The step a running scenario is on.
type CurrentStep struct {
	Index   int    `json:"index"`
	Keyword string `json:"keyword"`
	Text    string `json:"text"`
}

// One step of a scenario, as written, and how it went.
type Step struct {
	Index    int    `json:"index"`
	Keyword  string `json:"keyword"`
	Text     string `json:"text"`
	State    string `json:"state,omitempty"`
	Duration *int64 `json:"duration,omitempty"`
	Error    string `json:"error,omitempty"`
	Expected string `json:"expected,omitempty"`
	Actual   string `json:"actual,omitempty"`
}

// The API's Preset.
type Preset struct {
	Name              string            `json:"name"`
	File              string            `json:"file"`
	Tag               string            `json:"tag"`
	NumberOfScenarios int               `json:"numberOfScenarios"`
	Parameters        []PresetParameter `json:"parameters"`
}

// One value of a preset: as written, and as a run reads it.
type PresetParameter struct {
	Name          string `json:"name"`
	Value         string `json:"value"`
	ResolvedValue string `json:"resolvedValue"`
}

// A scenario a preset's tag reaches.
type PresetScenario struct {
	Path string `json:"path"`
	Name string `json:"name"`
	Line int    `json:"line"`
}

// The API's Plugin.
type Plugin struct {
	ID      string         `json:"id"`
	Name    string         `json:"name,omitempty"`
	Version string         `json:"version,omitempty"`
	Kind    string         `json:"kind,omitempty"`
	Setting []SettingEntry `json:"setting,omitempty"`
}

// One key of a configuration; a sensitive one carries no value.
type SettingEntry struct {
	Key       string `json:"key"`
	Value     any    `json:"value,omitempty"`
	Sensitive bool   `json:"sensitive,omitzero"`
}

func (c *Client) Projects(ctx context.Context) ([]Item[Project], error) {
	return list[Project](ctx, c, "/project", nil)
}

func (c *Client) Project(ctx context.Context, name string) (Item[Project], error) {
	return one[Project](ctx, c, "/project/"+url.PathEscape(name))
}

// The executions of project, or of every project when it is empty.
func (c *Client) Executions(ctx context.Context, project string, states ...string) ([]Item[Execution], error) {
	query := url.Values{}
	if project != "" {
		query.Set("project", project)
	}
	for _, s := range states {
		query.Add("state", s)
	}
	return list[Execution](ctx, c, "/execution", query)
}

func (c *Client) Execution(ctx context.Context, id string) (Item[Execution], error) {
	return one[Execution](ctx, c, "/execution/"+url.PathEscape(id))
}

func (c *Client) Features(ctx context.Context, execution string) ([]Item[Feature], error) {
	return list[Feature](ctx, c, "/execution/"+url.PathEscape(execution)+"/feature", nil)
}

func (c *Client) Scenarios(ctx context.Context, execution string) ([]Item[Scenario], error) {
	return list[Scenario](ctx, c, "/execution/"+url.PathEscape(execution)+"/scenario", nil)
}

func (c *Client) Scenario(ctx context.Context, execution, id string) (Item[Scenario], error) {
	return one[Scenario](ctx, c, "/execution/"+url.PathEscape(execution)+"/scenario/"+url.PathEscape(id))
}

func (c *Client) Presets(ctx context.Context, project string) ([]Item[Preset], error) {
	return list[Preset](ctx, c, "/project/"+url.PathEscape(project)+"/preset", nil)
}

func (c *Client) PresetScenarios(ctx context.Context, project, preset string) ([]Item[PresetScenario], error) {
	return list[PresetScenario](ctx, c, "/project/"+url.PathEscape(project)+"/preset/"+url.PathEscape(preset)+"/scenario", nil)
}

func (c *Client) Plugins(ctx context.Context) ([]Item[Plugin], error) {
	return list[Plugin](ctx, c, "/plugin", nil)
}

// How many sentences of the vocabulary each source declares: core, or a plugin by its alias.
func (c *Client) SentencesBySource(ctx context.Context) (map[string]int, error) {
	vocabulary, err := one[struct {
		Spec struct {
			Sentences []struct {
				Source string `json:"source"`
			} `json:"sentences"`
		} `json:"spec"`
	}](ctx, c, "/vocabulary")
	if err != nil {
		return nil, err
	}
	out := map[string]int{}
	for _, s := range vocabulary.Value.Spec.Sentences {
		out[s.Source]++
	}
	return out, nil
}

func (c *Client) Configuration(ctx context.Context) ([]Item[SettingEntry], error) {
	return list[SettingEntry](ctx, c, "/configuration", nil)
}

// Every item of a list: the API returns them all when no limit is given.
func list[T any](ctx context.Context, c *Client, path string, query url.Values) ([]Item[T], error) {
	resp, err := c.Get(ctx, path, query)
	if err != nil {
		return nil, err
	}
	var raws []jsontext.Value
	if err := json.Unmarshal(resp.Body, &raws); err != nil {
		return nil, fmt.Errorf("GET %s: read the answer: %w", path, err)
	}
	items := make([]Item[T], len(raws))
	for i, raw := range raws {
		items[i].Raw = raw
		if err := json.Unmarshal(raw, &items[i].Value); err != nil {
			return nil, fmt.Errorf("GET %s: read the answer: %w", path, err)
		}
	}
	return items, nil
}

func one[T any](ctx context.Context, c *Client, path string) (Item[T], error) {
	resp, err := c.Get(ctx, path, nil)
	if err != nil {
		return Item[T]{}, err
	}
	item := Item[T]{Raw: jsontext.Value(resp.Body)}
	if err := json.Unmarshal(resp.Body, &item.Value); err != nil {
		return Item[T]{}, fmt.Errorf("GET %s: read the answer: %w", path, err)
	}
	return item, nil
}

// What add project sends: the Git URI, its ref and folder, and the project's name in home.
type AddProject struct {
	Name        string   `json:"name"`
	URI         string   `json:"uri"`
	Ref         string   `json:"ref,omitempty"`
	SubPath     string   `json:"subPath,omitempty"`
	Description string   `json:"description,omitempty"`
	Tags        []string `json:"tags,omitempty"`
}

// The API's ValidateRequest: a project by name, and the scenarios selected.
type Validate struct {
	Project  string   `json:"project"`
	Scenario []string `json:"scenario,omitempty"`
}

// Clones the project into home; the server refuses a name home holds and a URI git does not accept.
func (c *Client) AddProject(ctx context.Context, req AddProject) (Item[Project], error) {
	return send[Project](ctx, c, http.MethodPost, "/project", req)
}

// Deletes the project's executions, then its folder in home; refused while one of them runs.
func (c *Client) RemoveProject(ctx context.Context, name string) error {
	_, err := c.Do(ctx, http.MethodDelete, "/project/"+url.PathEscape(name), nil, nil)
	return err
}

// Asks the execution to stop: its running steps fail and clean up; refused once it ended.
func (c *Client) StopExecution(ctx context.Context, id string) (Item[Execution], error) {
	return send[Execution](ctx, c, http.MethodPatch, "/execution/"+url.PathEscape(id), map[string]string{"state": "CANCELLING"})
}

// Deletes a finished execution, its record and its report; refused while it runs.
func (c *Client) RemoveExecution(ctx context.Context, id string) error {
	_, err := c.Do(ctx, http.MethodDelete, "/execution/"+url.PathEscape(id), nil, nil)
	return err
}

// Checks a project's files without running them; the answer is the validation's JSON.
func (c *Client) Validate(ctx context.Context, req Validate) ([]byte, error) {
	resp, err := c.Do(ctx, http.MethodPost, "/validation", nil, req)
	if err != nil {
		return nil, err
	}
	return resp.Body, nil
}

func send[T any](ctx context.Context, c *Client, method, path string, body any) (Item[T], error) {
	resp, err := c.Do(ctx, method, path, nil, body)
	if err != nil {
		return Item[T]{}, err
	}
	item := Item[T]{Raw: jsontext.Value(resp.Body)}
	if err := json.Unmarshal(resp.Body, &item.Value); err != nil {
		return Item[T]{}, fmt.Errorf("%s %s: read the answer: %w", method, path, err)
	}
	return item, nil
}
