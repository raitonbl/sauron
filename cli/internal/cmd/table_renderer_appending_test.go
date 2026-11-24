package cmd

import (
	"errors"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/delfimarime/sauron/cli/internal/service"
)

func TestAppendingTableRenderer(t *testing.T) {
	errPipeline := errors.New("gitlab: pipeline 123: failed")
	errFolder := errors.New("setup: scenario folder: disk full")
	health := tableScenario("smoke.feature", 3, "Answers on /health", "", "Given the service is up", "Then the health endpoint answers")
	deploy := tableScenario("deploy.feature", 12, "Deploys on tag", "db", "Given a tag is pushed", "When the pipeline runs", "Then the pipeline succeeds")
	rollback := tableScenario("rollback.feature", 8, "Rolls back a bad tag", "", "Given a tag is pushed", "When the pipeline runs")
	publish := tableScenario("publish.feature", 44, "Publishes a snapshot", "", "Given a snapshot is built")
	s := time.Second
	// The events as the run's tracker sends them: the steps skipped after a failure, or after a
	// failed setup, still start.
	events := []service.Event{
		evRunStarted(health, deploy, rollback, publish),
		evStarted(health, 0),
		evStepStarted(health, 0, 0),
		evStarted(deploy, s),
		evStepStarted(deploy, 0, s),
		evWaiting(publish, 2*s),
		evStarted(rollback, 3*s),
		evStepStarted(rollback, 0, 3*s),
		evStepFinished(rollback, 0, service.StepStatusSkipped, nil, 3*s),
		evStepStarted(rollback, 1, 3*s),
		evStepFinished(rollback, 1, service.StepStatusSkipped, nil, 3*s),
		evFinished(service.ScenarioResult{Scenario: rollback.Scenario, Outcome: service.OutcomeFailed, Err: errFolder}, 3*s),
		evStepFinished(health, 0, service.StepStatusPassed, nil, 4*s),
		evStepStarted(health, 1, 5*s),
		evStepFinished(health, 1, service.StepStatusPassed, nil, 9*s),
		evFinished(service.ScenarioResult{Scenario: health.Scenario, Outcome: service.OutcomePassed, Step: 2, StepStatus: service.StepStatusPassed, Duration: 9 * s}, 9*s),
		evDraining(10 * s),
		evFinished(service.ScenarioResult{Scenario: publish.Scenario, Outcome: service.OutcomeSkipped, Reason: service.OutcomeReasonDrained, Err: errBoom}, 10*s),
		evStepFinished(deploy, 0, service.StepStatusPassed, nil, 19*s),
		evStepStarted(deploy, 1, 20*s),
		evStepFinished(deploy, 1, service.StepStatusFailed, errPipeline, 29*s),
		evStepStarted(deploy, 2, 29*s),
		evStepFinished(deploy, 2, service.StepStatusSkipped, nil, 29*s),
		evFinished(service.ScenarioResult{Scenario: deploy.Scenario, Outcome: service.OutcomeFailed, Step: 2, StepStatus: service.StepStatusFailed, Duration: 28 * s, Err: errPipeline}, 29*s),
		service.RunFinished{At: epochPlus(30 * s)},
	}
	tests := []struct {
		name     string
		events   []service.Event
		golden   string
		writeErr error
		wantErr  error
		wantMsg  string
	}{
		{name: "a run with a failed setup, a pass, a drained skip and a failure", events: events, golden: "appending_table_renderer.golden"},
		{name: "an output that cannot be written", events: events[:3], writeErr: errWrite, wantErr: errWrite, wantMsg: "write progress"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Arrange
			out, written := newWriter(t, tt.writeErr)
			r := newAppendingTableRenderer(out)
			table := newProgressTable()

			// Act
			for _, e := range tt.events {
				table.apply(e)
				r.draw(table)
			}
			err := r.Close()

			// Assert
			if tt.wantErr != nil {
				require.ErrorIs(t, err, tt.wantErr)
				assert.ErrorContains(t, err, tt.wantMsg)
				return
			}
			require.NoError(t, err)
			want, readErr := os.ReadFile(filepath.Join("testdata", tt.golden))
			require.NoError(t, readErr)
			assert.Equal(t, string(want), written.String())
			assert.NotContains(t, written.String(), "\x1b", "no ANSI byte")
		})
	}
}
