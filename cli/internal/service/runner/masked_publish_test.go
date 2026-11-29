package runner

import (
	"fmt"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/raitonbl/sauron/cli/internal/app/config"
	"github.com/raitonbl/sauron/cli/internal/service"
)

// withoutErr splits an event into the event without its error, and that error.
func withoutErr(e service.Event) (service.Event, error) {
	switch e := e.(type) {
	case service.StepFinishedEvent:
		err := e.Err
		e.Err = nil
		return e, err
	case service.ScenarioFinishedEvent:
		err := e.Result.Err
		e.Result.Err = nil
		return e, err
	case service.RunFinishedEvent:
		err := e.Err
		e.Err = nil
		return e, err
	default:
		return e, nil
	}
}

func TestNewMaskedPublishMasks(t *testing.T) {
	const secret = "s3cr3t-token"
	leaked := fmt.Errorf("gitlab: token %s refused, again %s: %w", secret, secret, errBoom)
	scenario := service.Scenario{Source: service.Source{Path: "a.feature"}}
	tests := []struct {
		name    string
		event   service.Event
		wantErr error
		wantMsg string
	}{
		{
			name:    "a step's error",
			event:   service.StepFinishedEvent{Scenario: scenario, Index: 2, Status: service.StepStatusFailed, Err: leaked},
			wantErr: errBoom,
			wantMsg: "gitlab: token *** refused, again ***: boom",
		},
		{
			name:    "a scenario's error",
			event:   service.ScenarioFinishedEvent{Result: service.ScenarioResult{Scenario: scenario, Outcome: service.OutcomeFailed, Step: 3, Err: leaked}},
			wantErr: errBoom,
			wantMsg: "gitlab: token *** refused, again ***: boom",
		},
		{
			name:    "the run's error",
			event:   service.RunFinishedEvent{Err: leaked},
			wantErr: errBoom,
			wantMsg: "gitlab: token *** refused, again ***: boom",
		},
		{
			name:    "an error without a secret is kept as it is",
			event:   service.RunFinishedEvent{Err: fmt.Errorf("gitlab: refused: %w", errBoom)},
			wantErr: errBoom,
			wantMsg: "gitlab: refused: boom",
		},
		{
			name:  "no error stays none",
			event: service.StepFinishedEvent{Scenario: scenario, Index: 1, Status: service.StepStatusPassed},
		},
		{
			name:  "an event without an error passes unchanged",
			event: service.ScenarioStartedEvent{Scenario: scenario, TraceID: "t"},
		},
		{
			name:  "the cancel passes unchanged",
			event: service.RunCancellingEvent{At: time.Date(2026, 11, 24, 10, 0, 0, 0, time.UTC)},
		},
		{
			name: "the run's start passes unchanged",
			event: service.RunStartedEvent{
				RunID: "01JDZ8K3V7Q2M4N6P8R0S2T4V6", Name: "Release check", Path: "/c/smoke",
				Features:  []service.PlannedFeature{{ID: "01JDZ8K3V7Q2M4N6P8R0S2T4V7", Name: "Smoke", Source: scenario.Source}},
				Scenarios: []service.PlannedScenario{{Scenario: scenario, FeatureID: "01JDZ8K3V7Q2M4N6P8R0S2T4V7", Lines: []int64{3}, Directory: "a/s"}},
			},
		},
		{
			name: "the engine's activity passes unchanged",
			event: service.ScenarioEngineActivityChangedEvent{Scenario: scenario, Activity: service.EngineActivity{
				Branch: "sauron/a", Commit: "9fceb02", MergeRequestID: 42, MergeRequestURL: "https://gitlab.local/group/x/-/merge_requests/42",
				GitEvent: "merge_request", GitEventAt: time.Date(2026, 11, 24, 10, 0, 0, 0, time.UTC),
				Workflows: []service.WorkflowRun{{ID: "1001", URL: "https://gitlab.local/group/x/-/pipelines/1001"}},
			}},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Arrange
			mask := config.NewSecretMask(config.Configuration{})
			bus, received := recordingBus()
			publish := newMaskedPublish(mask, bus)
			// added after newMaskedPublish: the mask is read at each event.
			mask.Add(secret)

			// Act
			publish(tt.event)
			bus.Close()
			bus.Wait()

			// Assert
			got := received()
			require.Len(t, got, 1)
			gotEvent, gotErr := withoutErr(got[0])
			wantEvent, original := withoutErr(tt.event)
			assert.Equal(t, wantEvent, gotEvent, "only the error changes")
			if tt.wantErr == nil {
				assert.NoError(t, gotErr)
				return
			}
			assert.ErrorIs(t, gotErr, tt.wantErr)
			assert.ErrorIs(t, gotErr, original, "the masked error still wraps the event's")
			assert.EqualError(t, gotErr, tt.wantMsg)
		})
	}
}

// TestNewMaskedPublishMasksAtEachEvent: a secret the mask learns between two events is masked in the
// second only.
func TestNewMaskedPublishMasksAtEachEvent(t *testing.T) {
	// Arrange
	const secret = "s3cr3t-token"
	leaked := fmt.Errorf("gitlab: token %s refused: %w", secret, errBoom)
	mask := config.NewSecretMask(config.Configuration{})
	bus, received := recordingBus()
	publish := newMaskedPublish(mask, bus)

	// Act
	publish(service.StepFinishedEvent{Index: 1, Err: leaked})
	mask.Add(secret)
	publish(service.StepFinishedEvent{Index: 2, Err: leaked})
	bus.Close()
	bus.Wait()

	// Assert
	got := received()
	require.Len(t, got, 2)
	assert.EqualError(t, got[0].(service.StepFinishedEvent).Err, "gitlab: token s3cr3t-token refused: boom")
	assert.EqualError(t, got[1].(service.StepFinishedEvent).Err, "gitlab: token *** refused: boom")
}
