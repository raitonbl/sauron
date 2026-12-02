package model

import (
	"encoding/json"
	"errors"
	"time"
)

// RunState's JSON form. A feature lists no scenario: they are kept once, in the order written, and given back to their
// features on decode.
type runStateJSON struct {
	ID, Name, Path                       string
	State                                ExecutionState
	Err                                  string `json:",omitempty"`
	StartDate, DrainDate, CompletionDate time.Time
	Count                                ScenarioCount
	Features                             []FeatureState
	Groups                               []*GroupState
	Scenarios                            []*ScenarioState
}

// An error keeps its text only; FeatureSource.Root is dropped.
func (s RunState) MarshalJSON() ([]byte, error) {
	features := make([]FeatureState, len(s.Features))
	for i, f := range s.Features {
		features[i] = *f
		features[i].Source.Root = nil
		features[i].Scenarios = nil
	}
	//nolint:wrapcheck // called by encoding/json, which adds the context
	return json.Marshal(runStateJSON{
		ID: s.ID, Name: s.Name, Path: s.Path,
		State:     s.State,
		Err:       errorText(s.Err),
		StartDate: s.StartDate, DrainDate: s.DrainDate, CompletionDate: s.CompletionDate,
		Count:     s.Count,
		Features:  features,
		Groups:    s.Groups,
		Scenarios: s.scenarios,
	})
}

// Rebuilds the indexes Apply finds scenarios, features and groups by.
func (s *RunState) UnmarshalJSON(content []byte) error {
	var v runStateJSON
	if err := json.Unmarshal(content, &v); err != nil {
		return err //nolint:wrapcheck // called by encoding/json, which adds the context
	}
	*s = RunState{
		ID: v.ID, Name: v.Name, Path: v.Path,
		State:     v.State,
		Err:       textError(v.Err),
		StartDate: v.StartDate, DrainDate: v.DrainDate, CompletionDate: v.CompletionDate,
		Count:     v.Count,
		Groups:    v.Groups,
		scenarios: v.Scenarios,
	}
	if s.State == "" {
		return nil
	}
	s.featuresByID = make(map[string]*FeatureState, len(v.Features))
	for i := range v.Features {
		f := &v.Features[i]
		s.Features = append(s.Features, f)
		s.featuresByID[f.ID] = f
	}
	s.scenariosByLocation = make(map[string]*ScenarioState, len(v.Scenarios))
	s.scenariosByID = make(map[string]*ScenarioState, len(v.Scenarios))
	for _, sc := range v.Scenarios {
		if f := s.featuresByID[sc.FeatureID]; f != nil {
			f.Scenarios = append(f.Scenarios, sc)
		}
		s.scenariosByLocation[sc.Pickle.Location()] = sc
		if sc.Pickle.Pickle != nil {
			s.scenariosByID[sc.Pickle.Id] = sc
		}
	}
	s.groupsByName = make(map[string]*GroupState, len(v.Groups))
	for _, g := range v.Groups {
		s.groupsByName[g.Name] = g
	}
	return nil
}

type scenarioStateJSON struct {
	plainScenarioState
	Err string `json:",omitempty"`
}

type plainScenarioState ScenarioState

func (s ScenarioState) MarshalJSON() ([]byte, error) {
	s.Pickle.Source.Root = nil
	//nolint:wrapcheck // called by encoding/json, which adds the context
	return json.Marshal(scenarioStateJSON{plainScenarioState(s), errorText(s.Err)})
}

func (s *ScenarioState) UnmarshalJSON(content []byte) error {
	var v scenarioStateJSON
	if err := json.Unmarshal(content, &v); err != nil {
		return err //nolint:wrapcheck // called by encoding/json, which adds the context
	}
	*s = ScenarioState(v.plainScenarioState)
	s.Err = textError(v.Err)
	return nil
}

type stepStateJSON struct {
	plainStepState
	Err string `json:",omitempty"`
}

type plainStepState StepState

func (s StepState) MarshalJSON() ([]byte, error) {
	//nolint:wrapcheck // called by encoding/json, which adds the context
	return json.Marshal(stepStateJSON{plainStepState(s), errorText(s.Err)})
}

func (s *StepState) UnmarshalJSON(content []byte) error {
	var v stepStateJSON
	if err := json.Unmarshal(content, &v); err != nil {
		return err //nolint:wrapcheck // called by encoding/json, which adds the context
	}
	*s = StepState(v.plainStepState)
	s.Err = textError(v.Err)
	return nil
}

func errorText(err error) string {
	if err == nil {
		return ""
	}
	return err.Error()
}

func textError(text string) error {
	if text == "" {
		return nil
	}
	return errors.New(text)
}
