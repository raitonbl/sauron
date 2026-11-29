package usecase

import (
	"encoding/json"
	"fmt"

	"github.com/raitonbl/sauron/cli/internal/service"
)

const (
	EventTypeExecutionCreate               = "ExecutionCreateEvent"
	EventTypeExecutionStateChange          = "ExecutionStateChangeEvent"
	EventTypeExecutionAttributeValueChange = "ExecutionAttributeValueChangeEvent"
	EventTypeExecutionDelete               = "ExecutionDeleteEvent"
	EventTypeScenarioStateChange           = "ScenarioStateChangeEvent"
	EventTypeScenarioAttributeValueChange  = "ScenarioAttributeValueChangeEvent"
	EventTypeStreamReset                   = "StreamResetEvent"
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

// apiEventOf marshals payload once; a payload that cannot be marshalled panics.
func apiEventOf(executionID string, audience service.Audience, eventType string, payload any) service.APIEvent {
	data, err := json.Marshal(payload)
	if err != nil {
		panic(fmt.Sprintf("api event: marshal %s: %v", eventType, err))
	}
	return service.APIEvent{ExecutionID: executionID, Audience: audience, Type: eventType, Data: data}
}
