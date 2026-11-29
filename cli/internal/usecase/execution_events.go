package usecase

import (
	"encoding/json"
	"fmt"

	"github.com/raitonbl/sauron/cli/internal/service"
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

// The four Execution* events are keyed by resource: {"execution": …}.
type executionCreateEvent struct {
	Execution Execution `json:"execution"`
}

type executionStateChangeEvent = executionCreateEvent

type executionAttributeValueChangeEvent struct {
	Execution executionCounts `json:"execution"`
}

type executionCounts struct {
	ID            string                `json:"id"`
	ScenarioCount service.ScenarioCount `json:"scenarioCount"`
}

type executionDeleteEvent struct {
	Execution executionRef `json:"execution"`
}

type executionRef struct {
	ID string `json:"id"`
}

type scenarioStateChangeEvent struct {
	ExecutionID string `json:"executionId"`
	// Scenario is the list form.
	Scenario Scenario `json:"scenario"`
	// Feature is the scenario's, whole: its state and dates are the fold's.
	Feature        Feature               `json:"feature"`
	ExecutionCount service.ScenarioCount `json:"executionCount"`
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

func scenarioStateChangeEventOf(executionID string, state *service.RunState, sc *service.ScenarioState) scenarioStateChangeEvent {
	return scenarioStateChangeEvent{
		ExecutionID:    executionID,
		Scenario:       scenarioOf(sc, false),
		Feature:        featureOf(state.Feature(sc.FeatureID)),
		ExecutionCount: state.Count,
	}
}

// scenarioAttributeValueChangeEventOf carries step when not nil, and the engine when activity is true.
func scenarioAttributeValueChangeEventOf(executionID string, sc *service.ScenarioState, step *service.StepState, activity bool) scenarioAttributeValueChangeEvent {
	p := scenarioAttributeValueChangeEvent{
		ExecutionID: executionID,
		Scenario:    scenarioProgress{CurrentStep: currentStepOf(sc), FinishedStepCount: sc.FinishedStepCount()},
	}
	if sc.Scenario.Pickle != nil {
		p.Scenario.ID = sc.Scenario.Id
	}
	if step != nil {
		s := stepOf(*step)
		p.Step = &s
	}
	if activity {
		p.Engine = engineOf(sc.Activity)
	}
	return p
}

// encodeExecutionChange is the server's service.EventEncoder: the payload's JSON, encoded once.
func encodeExecutionChange(c service.ExecutionChange) service.APIEvent {
	id := c.Execution.ID
	switch c.Kind {
	case service.ExecutionCreated:
		return apiEventOf(id, service.AudienceAll, eventTypeExecutionCreate, executionCreateEvent{Execution: executionOf(c.Execution)})
	case service.ExecutionStateChanged:
		return apiEventOf(id, service.AudienceAll, eventTypeExecutionStateChange, executionStateChangeEvent{Execution: executionOf(c.Execution)})
	case service.ExecutionCountsChanged:
		return apiEventOf(id, service.AudienceOverview, eventTypeExecutionAttributeValueChange,
			executionAttributeValueChangeEvent{Execution: executionCounts{ID: id, ScenarioCount: c.Execution.Count}})
	case service.ExecutionDeleted:
		return apiEventOf(id, service.AudienceAll, eventTypeExecutionDelete, executionDeleteEvent{Execution: executionRef{ID: id}})
	case service.ScenarioStateChanged:
		return apiEventOf(id, service.AudienceExecution, eventTypeScenarioStateChange, scenarioStateChangeEventOf(id, c.Run, c.Scenario))
	case service.ScenarioAttributeChanged:
		return apiEventOf(id, service.AudienceExecution, eventTypeScenarioAttributeValueChange,
			scenarioAttributeValueChangeEventOf(id, c.Scenario, c.Step, c.Activity))
	default:
		panic(fmt.Sprintf("usecase: encode: unknown change kind %d", c.Kind))
	}
}

// apiEventOf marshals payload once; a payload that cannot be marshalled panics.
func apiEventOf(executionID string, audience service.Audience, eventType string, payload any) service.APIEvent {
	data, err := json.Marshal(payload)
	if err != nil {
		panic(fmt.Sprintf("usecase: encode %s: %v", eventType, err))
	}
	return service.APIEvent{ExecutionID: executionID, Audience: audience, Type: eventType, Data: data}
}
