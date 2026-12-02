package runner

import (
	"fmt"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/raitonbl/sauron/cli/internal/app/config"
	"github.com/raitonbl/sauron/cli/internal/execution/model"
)

func withoutErr(e model.Event) (model.Event, error) {
	switch e := e.(type) {
	case model.StepFinishedEvent:
		err := e.Err
		e.Err = nil
		return e, err
	case model.ScenarioFinishedEvent:
		err := e.Result.Err
		e.Result.Err = nil
		return e, err
	case model.RunFinishedEvent:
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
	scenario := model.SourcedPickle{Source: model.FeatureSource{Path: "a.feature"}}
	tests := []struct {
		name  string
		event model.Event
		// The event published, when more than its error changes.
		want    model.Event
		wantErr error
		wantMsg string
	}{
		{
			name:    "a step's error",
			event:   model.StepFinishedEvent{Scenario: scenario, Index: 2, Status: model.StepStatusFailed, Err: leaked},
			wantErr: errBoom,
			wantMsg: "gitlab: token *** refused, again ***: boom",
		},
		{
			name:    "a scenario's error",
			event:   model.ScenarioFinishedEvent{Result: model.ScenarioResult{Scenario: scenario, Outcome: model.OutcomeFailed, LastStepNumber: 3, Err: leaked}},
			wantErr: errBoom,
			wantMsg: "gitlab: token *** refused, again ***: boom",
		},
		{
			name:    "the run's error",
			event:   model.RunFinishedEvent{Err: leaked},
			wantErr: errBoom,
			wantMsg: "gitlab: token *** refused, again ***: boom",
		},
		{
			name:  "a step's progress",
			event: model.StepProgressedEvent{Scenario: scenario, Progress: model.StepProgress{Message: "Waiting for gitlab: token " + secret, Attempt: 2}},
			want:  model.StepProgressedEvent{Scenario: scenario, Progress: model.StepProgress{Message: "Waiting for gitlab: token ***", Attempt: 2}},
		},
		{
			name:    "an error without a secret is kept as it is",
			event:   model.RunFinishedEvent{Err: fmt.Errorf("gitlab: refused: %w", errBoom)},
			wantErr: errBoom,
			wantMsg: "gitlab: refused: boom",
		},
		{
			name:  "no error stays none",
			event: model.StepFinishedEvent{Scenario: scenario, Index: 1, Status: model.StepStatusPassed},
		},
		{
			name:  "an event without an error passes unchanged",
			event: model.ScenarioStartedEvent{Scenario: scenario, TraceID: "t"},
		},
		{
			name:  "the cancel passes unchanged",
			event: model.RunCancellingEvent{At: time.Date(2026, 11, 24, 10, 0, 0, 0, time.UTC)},
		},
		{
			name: "the run's start passes unchanged",
			event: model.RunStartedEvent{
				RunID: "01JDZ8K3V7Q2M4N6P8R0S2T4V6", Name: "Release check", Path: "/c/smoke",
				Features:  []model.Feature{{ID: "01JDZ8K3V7Q2M4N6P8R0S2T4V7", Name: "Smoke", Source: scenario.Source}},
				Scenarios: []model.Scenario{{Pickle: scenario, FeatureID: "01JDZ8K3V7Q2M4N6P8R0S2T4V7", StepLines: []int64{3}, Directory: "a/s"}},
			},
		},
		{
			name: "the engine's activity passes unchanged",
			event: model.ScenarioEngineActivityChangedEvent{Scenario: scenario, Activity: model.EngineActivity{
				Branch: "sauron/a", Commit: "9fceb02", MergeRequestID: 42, MergeRequestURL: "https://gitlab.local/group/x/-/merge_requests/42",
				GitEvent: "merge_request", GitEventAt: time.Date(2026, 11, 24, 10, 0, 0, 0, time.UTC),
				Workflows: []model.WorkflowRun{{ID: "1001", URL: "https://gitlab.local/group/x/-/pipelines/1001"}},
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
			if tt.want != nil {
				wantEvent = tt.want
			}
			assert.Equal(t, wantEvent, gotEvent, "only the error or the progress changes")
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

func TestNewMaskedPublishMasksAtEachEvent(t *testing.T) {
	// Arrange
	const secret = "s3cr3t-token"
	leaked := fmt.Errorf("gitlab: token %s refused: %w", secret, errBoom)
	mask := config.NewSecretMask(config.Configuration{})
	bus, received := recordingBus()
	publish := newMaskedPublish(mask, bus)

	// Act
	publish(model.StepFinishedEvent{Index: 1, Err: leaked})
	mask.Add(secret)
	publish(model.StepFinishedEvent{Index: 2, Err: leaked})
	bus.Close()
	bus.Wait()

	// Assert
	got := received()
	require.Len(t, got, 2)
	assert.EqualError(t, got[0].(model.StepFinishedEvent).Err, "gitlab: token s3cr3t-token refused: boom")
	assert.EqualError(t, got[1].(model.StepFinishedEvent).Err, "gitlab: token *** refused: boom")
}
