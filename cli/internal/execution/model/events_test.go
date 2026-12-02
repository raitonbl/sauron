package model

import (
	"errors"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
)

func TestMapErrors(t *testing.T) {
	boom := errors.New("boom")
	mapped := errors.New("mapped")
	tests := []struct {
		name  string
		event Event
		want  Event
	}{
		{name: "StepFinishedEvent", event: StepFinishedEvent{Index: 1, Err: boom}, want: StepFinishedEvent{Index: 1, Err: mapped}},
		{
			name:  "ScenarioFinishedEvent",
			event: ScenarioFinishedEvent{Result: ScenarioResult{Outcome: OutcomeFailed, Err: boom}},
			want:  ScenarioFinishedEvent{Result: ScenarioResult{Outcome: OutcomeFailed, Err: mapped}},
		},
		{name: "RunFinishedEvent", event: RunFinishedEvent{Err: boom}, want: RunFinishedEvent{Err: mapped}},
		{name: "an event with no error", event: RunDrainingEvent{}, want: RunDrainingEvent{}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Act
			got := MapErrors(tt.event, func(error) error { return mapped })

			// Assert
			assert.Equal(t, tt.want, got)
		})
	}
}

func TestEngineActivityIsZero(t *testing.T) {
	tests := []struct {
		name     string
		activity EngineActivity
		want     bool
	}{
		{name: "zero", want: true},
		{name: "a branch", activity: EngineActivity{Branch: "main"}},
		{name: "a merge request", activity: EngineActivity{MergeRequestID: 1}},
		{name: "a git event's time only", activity: EngineActivity{GitEventAt: time.Unix(1, 0)}},
		{name: "a workflow", activity: EngineActivity{Workflows: []WorkflowRun{{ID: "1"}}}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Act
			got := tt.activity.IsZero()

			// Assert
			assert.Equal(t, tt.want, got)
		})
	}
}
