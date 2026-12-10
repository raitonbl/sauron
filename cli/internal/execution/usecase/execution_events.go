package usecase

import (
	"encoding/json"
	"fmt"

	"github.com/raitonbl/sauron/cli/internal/execution/model"
)

const (
	eventTypeExecutionCreate               = "ExecutionCreateEvent"
	eventTypeExecutionStateChange          = "ExecutionStateChangeEvent"
	eventTypeExecutionAttributeValueChange = "ExecutionAttributeValueChangeEvent"
	eventTypeExecutionDelete               = "ExecutionDeleteEvent"
	eventTypeScenarioStateChange           = "ScenarioStateChangeEvent"
	eventTypeScenarioAttributeValueChange  = "ScenarioAttributeValueChangeEvent"
	eventTypeStreamReset                   = "StreamResetEvent"
)

type executionCreateEvent struct {
	Execution Execution `json:"execution"`
}

type executionStateChangeEvent = executionCreateEvent

type executionAttributeValueChangeEvent struct {
	Execution executionCounts `json:"execution"`
}

type executionCounts struct {
	ID            string              `json:"id"`
	ScenarioCount model.ScenarioCount `json:"scenarioCount"`
}

type executionDeleteEvent struct {
	Execution executionRef `json:"execution"`
}

type executionRef struct {
	ID      string `json:"id"`
	Project string `json:"project,omitempty"`
}

type scenarioStateChangeEvent struct {
	ExecutionID string   `json:"executionId"`
	Scenario    Scenario `json:"scenario"`
	// The scenario's feature, whole, as the run's state has it after this change.
	Feature        Feature             `json:"feature"`
	ExecutionCount model.ScenarioCount `json:"executionCount"`
}

type scenarioAttributeValueChangeEvent struct {
	ExecutionID string           `json:"executionId"`
	Scenario    scenarioProgress `json:"scenario"`
	Step        *Step            `json:"step,omitempty"`
	Engine      *Engine          `json:"engine,omitempty"`
}

type scenarioProgress struct {
	ID                string       `json:"id"`
	CurrentStep       *CurrentStep `json:"currentStep,omitempty"`
	FinishedStepCount int          `json:"finishedStepCount"`
}

func scenarioStateChangeEventOf(executionID string, state *model.RunState, sc *model.ScenarioState) scenarioStateChangeEvent {
	return scenarioStateChangeEvent{
		ExecutionID:    executionID,
		Scenario:       listedScenarioOf(sc),
		Feature:        featureOf(state.Feature(sc.FeatureID)),
		ExecutionCount: state.Count,
	}
}

func scenarioAttributeValueChangeEventOf(executionID string, sc *model.ScenarioState, step *model.StepState, withEngine bool) scenarioAttributeValueChangeEvent {
	p := scenarioAttributeValueChangeEvent{
		ExecutionID: executionID,
		Scenario:    scenarioProgress{CurrentStep: currentStepOf(sc), FinishedStepCount: sc.FinishedStepCount()},
	}
	if sc.Pickle.Pickle != nil {
		p.Scenario.ID = sc.Pickle.Id
	}
	if step != nil {
		s := stepOf(*step)
		p.Step = &s
	}
	if withEngine {
		p.Engine = engineOf(sc.Activity)
	}
	return p
}

func encodeExecutionChange(c model.ExecutionChange) model.APIEvent {
	id := c.Execution.ID
	switch c.Kind {
	case model.ExecutionCreated:
		return apiEventOf(id, model.AudienceAll, eventTypeExecutionCreate, executionCreateEvent{Execution: NewExecution(c.Execution)})
	case model.ExecutionStateChanged:
		return apiEventOf(id, model.AudienceAll, eventTypeExecutionStateChange, executionStateChangeEvent{Execution: NewExecution(c.Execution)})
	case model.ExecutionCountsChanged:
		return apiEventOf(id, model.AudienceOverview, eventTypeExecutionAttributeValueChange,
			executionAttributeValueChangeEvent{Execution: executionCounts{ID: id, ScenarioCount: c.Execution.Count}})
	case model.ExecutionDeleted:
		return apiEventOf(id, model.AudienceAll, eventTypeExecutionDelete, executionDeleteEvent{Execution: executionRef{ID: id, Project: c.Execution.Project}})
	case model.ScenarioStateChanged:
		return apiEventOf(id, model.AudienceExecution, eventTypeScenarioStateChange, scenarioStateChangeEventOf(id, c.Run, c.Scenario))
	case model.ScenarioAttributeChanged:
		return apiEventOf(id, model.AudienceExecution, eventTypeScenarioAttributeValueChange,
			scenarioAttributeValueChangeEventOf(id, c.Scenario, c.Step, c.ActivityChanged))
	default:
		panic(fmt.Sprintf("usecase: encode: unknown change kind %d", c.Kind))
	}
}

func apiEventOf(executionID string, audience model.Audience, eventType string, payload any) model.APIEvent {
	data, err := json.Marshal(payload)
	if err != nil {
		panic(fmt.Sprintf("usecase: encode %s: %v", eventType, err))
	}
	return model.APIEvent{ExecutionID: executionID, Audience: audience, Type: eventType, Data: data}
}
