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

// The four Execution* payloads are keyed by resource: {"execution": …}.
type executionPayload struct {
	Execution Execution `json:"execution"`
}

type executionCountsPayload struct {
	Execution executionCounts `json:"execution"`
}

type executionCounts struct {
	ID            string                `json:"id"`
	ScenarioCount service.ScenarioCount `json:"scenarioCount"`
}

type executionRefPayload struct {
	Execution executionRef `json:"execution"`
}

type executionRef struct {
	ID string `json:"id"`
}

type scenarioStatePayload struct {
	ExecutionID string `json:"executionId"`
	// Scenario is the list form.
	Scenario Scenario `json:"scenario"`
	// Feature is the scenario's, whole: its state and dates are the fold's.
	Feature        Feature               `json:"feature"`
	ExecutionCount service.ScenarioCount `json:"executionCount"`
}

type scenarioAttributePayload struct {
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

func scenarioStatePayloadOf(executionID string, state *service.RunState, sc *service.ScenarioState) scenarioStatePayload {
	return scenarioStatePayload{
		ExecutionID:    executionID,
		Scenario:       scenarioOf(sc, false),
		Feature:        featureOf(state.Feature(sc.FeatureID)),
		ExecutionCount: state.Count,
	}
}

// scenarioAttributePayloadOf carries step when not nil, and the engine when activity is true.
func scenarioAttributePayloadOf(executionID string, sc *service.ScenarioState, step *service.StepState, activity bool) scenarioAttributePayload {
	p := scenarioAttributePayload{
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
		return apiEventOf(id, service.AudienceAll, eventTypeExecutionCreate, executionPayload{Execution: executionOf(c.Execution)})
	case service.ExecutionStateChanged:
		return apiEventOf(id, service.AudienceAll, eventTypeExecutionStateChange, executionPayload{Execution: executionOf(c.Execution)})
	case service.ExecutionCountsChanged:
		return apiEventOf(id, service.AudienceOverview, eventTypeExecutionAttributeValueChange,
			executionCountsPayload{Execution: executionCounts{ID: id, ScenarioCount: c.Execution.Count}})
	case service.ExecutionDeleted:
		return apiEventOf(id, service.AudienceAll, eventTypeExecutionDelete, executionRefPayload{Execution: executionRef{ID: id}})
	case service.ScenarioStateChanged:
		return apiEventOf(id, service.AudienceExecution, eventTypeScenarioStateChange, scenarioStatePayloadOf(id, c.Run, c.Scenario))
	case service.ScenarioAttributeChanged:
		return apiEventOf(id, service.AudienceExecution, eventTypeScenarioAttributeValueChange,
			scenarioAttributePayloadOf(id, c.Scenario, c.Step, c.Activity))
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
