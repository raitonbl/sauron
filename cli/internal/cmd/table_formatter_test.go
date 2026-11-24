package cmd

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"

	"github.com/delfimarime/sauron/cli/internal/service"
)

func TestTableFormatter(t *testing.T) {
	health := tableScenario("smoke.feature", 3, "Answers on /health", "", "Given the service is up", "Then the health endpoint answers")
	deploy := tableScenario("deploy.feature", 12, "Deploys on tag", "db", "Given a tag is pushed", "When the pipeline runs", "Then the pipeline succeeds")
	rollback := tableScenario("rollback.feature", 8, "Rolls back a bad tag", "db", "Given a tag is pushed", "When the pipeline runs")
	publish := tableScenario("publish.feature", 44, "Publishes a snapshot", "", "Given a", "And b", "Then c")
	plan := evRunStarted(health, deploy, rollback, publish)
	tests := []struct {
		name   string
		events []service.Event
		row    int
		now    time.Duration
		want   string
	}{
		{
			name: "a pending row has no age",
			row:  0,
			want: "Answers on /health     smoke.feature:3      <none>   Pending     0/2    -",
		},
		{
			name: "a running row ages up to now",
			events: []service.Event{
				evStarted(health, time.Second),
				evStepStarted(health, 0, time.Second),
				evStepFinished(health, 0, service.StepStatusPassed, nil, 2*time.Second),
				evStepStarted(health, 1, 2*time.Second),
			},
			row:  0,
			now:  6*time.Minute + 20*time.Second,
			want: "Answers on /health     smoke.feature:3      <none>   Running     2/2    6m19s",
		},
		{
			name: "a finished row keeps its duration whatever the time",
			events: []service.Event{
				evStarted(deploy, 0),
				evFinished(service.ScenarioResult{Scenario: deploy.Scenario, Outcome: service.OutcomeFailed, Step: 3, Duration: 31 * time.Second, Err: errBoom}, 31*time.Second),
			},
			row:  1,
			now:  time.Hour,
			want: "Deploys on tag         deploy.feature:12    db       Failed      3/3    31s",
		},
		{
			name: "the longest status still lines up",
			events: []service.Event{
				evStarted(publish, 0),
				evFinished(service.ScenarioResult{Scenario: publish.Scenario, Outcome: service.OutcomeErrored, Reason: service.OutcomeReasonUndefined, Step: 1, Duration: 4 * time.Second, Err: service.ErrNotImplemented}, 4*time.Second),
			},
			row:  3,
			want: "Publishes a snapshot   publish.feature:44   <none>   Undefined   1/3    4s",
		},
		{
			name: "a scenario that never started has no age",
			events: []service.Event{
				evFinished(service.ScenarioResult{Scenario: rollback.Scenario, Outcome: service.OutcomeSkipped, Reason: service.OutcomeReasonDrained}, time.Second),
			},
			row:  2,
			now:  time.Minute,
			want: "Rolls back a bad tag   rollback.feature:8   db       Skipped     0/2    -",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Arrange
			table := tableOf(append([]service.Event{plan}, tt.events...)...)
			f := newTableFormatter(table.rows)

			// Act
			got := f.row(table.rows[tt.row], epochPlus(tt.now))

			// Assert
			assert.Equal(t, tt.want, got)
			assert.Equal(t, strings.TrimRight(got, " "), got, "AGE is unpadded")
		})
	}
}

func TestTableFormatterHeader(t *testing.T) {
	// Arrange
	table := tableOf(evRunStarted(
		tableScenario("smoke.feature", 3, "Answers on /health", "", "Given a", "Then b"),
		tableScenario("deploy.feature", 12, "Deploys on tag", "db", "Given a", "When b", "Then c"),
		tableScenario("rollback.feature", 8, "Rolls back a bad tag", "db", "Given a", "Then b"),
		tableScenario("publish.feature", 44, "Publishes a snapshot", "", "Given a", "And b", "Then c"),
	))
	f := newTableFormatter(table.rows)

	// Act
	got := f.header()

	// Assert
	assert.Equal(t, "NAME                   FEATURE              GROUP    STATUS      STEP   AGE", got)
	for _, row := range table.rows {
		line := f.row(row, epoch)
		assert.Equal(t, strings.Index(got, "FEATURE"), strings.Index(line, row.scenario.Source.Path), "FEATURE lines up")
		assert.Equal(t, strings.Index(got, "STATUS"), strings.Index(line, "Pending"), "STATUS lines up")
	}
}

func TestTableFormatterErrorBlock(t *testing.T) {
	deploy := tableScenario("deploy.feature", 12, "Deploys on tag", "db", "Given a tag is pushed", "When the pipeline runs", "Then the pipeline succeeds")
	failedAt := func(step int, err error) []service.Event {
		events := []service.Event{evStarted(deploy, 0)}
		for i := range step - 1 {
			events = append(events, evStepStarted(deploy, i, 0), evStepFinished(deploy, i, service.StepStatusPassed, nil, 0))
		}
		return append(events, evStepStarted(deploy, step-1, 0), evStepFinished(deploy, step-1, service.StepStatusFailed, err, 0),
			evFinished(service.ScenarioResult{Scenario: deploy.Scenario, Outcome: service.OutcomeFailed, Step: step, StepStatus: service.StepStatusFailed, Err: err}, 0))
	}
	allPassed := func(err error) []service.Event {
		events := []service.Event{evStarted(deploy, 0)}
		for i := range 3 {
			events = append(events, evStepStarted(deploy, i, 0), evStepFinished(deploy, i, service.StepStatusPassed, nil, 0))
		}
		return append(events, evFinished(service.ScenarioResult{Scenario: deploy.Scenario, Outcome: service.OutcomeFailed, Step: 3, StepStatus: service.StepStatusPassed, Err: err}, 0))
	}
	pipelineFailed := errors.New("gitlab: pipeline 123: failed")
	tests := []struct {
		name   string
		events []service.Event
		result *service.ScenarioResult
		want   string
	}{
		{
			name:   "a failed step names itself and its error",
			events: failedAt(3, pipelineFailed),
			want:   "  Step 3/3: Then the pipeline succeeds\n  Error:    gitlab: pipeline 123: failed",
		},
		{
			name:   "a multi-line error is indented under the first line",
			events: failedAt(1, errors.New("first\nsecond\nthird")),
			want:   "  Step 1/3: Given a tag is pushed\n  Error:    first\n            second\n            third",
		},
		{
			name: "an error before any step is the setup's, whose steps were all skipped",
			events: []service.Event{
				evStarted(deploy, 0),
				evStepStarted(deploy, 0, 0), evStepFinished(deploy, 0, service.StepStatusSkipped, nil, 0),
				evStepStarted(deploy, 1, 0), evStepFinished(deploy, 1, service.StepStatusSkipped, nil, 0),
				evStepStarted(deploy, 2, 0), evStepFinished(deploy, 2, service.StepStatusSkipped, nil, 0),
				evFinished(service.ScenarioResult{Scenario: deploy.Scenario, Outcome: service.OutcomeErrored, Err: errors.New("executor: folder")}, 0),
			},
			want: "  Setup:    executor: folder",
		},
		{
			name:   "an error after every step passed is the cleanup's",
			events: allPassed(errors.New("cleanup: boom")),
			want:   "  Cleanup:  cleanup: boom",
		},
		{
			name:   "a result alone names the step it stopped at",
			result: &service.ScenarioResult{Scenario: deploy.Scenario, Outcome: service.OutcomeFailed, Step: 2, StepStatus: service.StepStatusFailed, Err: pipelineFailed},
			want:   "  Step 2/3: When the pipeline runs\n  Error:    gitlab: pipeline 123: failed",
		},
		{
			name:   "a result alone whose last step failed names that step",
			result: &service.ScenarioResult{Scenario: deploy.Scenario, Outcome: service.OutcomeFailed, Step: 3, StepStatus: service.StepStatusFailed, Err: pipelineFailed},
			want:   "  Step 3/3: Then the pipeline succeeds\n  Error:    gitlab: pipeline 123: failed",
		},
		{
			name:   "a result alone whose last step passed is the cleanup's",
			result: &service.ScenarioResult{Scenario: deploy.Scenario, Outcome: service.OutcomeFailed, Step: 3, StepStatus: service.StepStatusPassed, Err: errors.New("cleanup: boom")},
			want:   "  Cleanup:  cleanup: boom",
		},
		{
			name:   "a result alone without a step is the setup's",
			result: &service.ScenarioResult{Scenario: deploy.Scenario, Outcome: service.OutcomeErrored, Step: 0, Err: pipelineFailed},
			want:   "  Setup:    gitlab: pipeline 123: failed",
		},
		{
			name:   "a timed out scenario has its block",
			result: &service.ScenarioResult{Scenario: deploy.Scenario, Outcome: service.OutcomeFailed, Reason: service.OutcomeReasonTimedOut, Step: 3, StepStatus: service.StepStatusFailed, Err: context.DeadlineExceeded},
			want:   "  Step 3/3: Then the pipeline succeeds\n  Error:    context deadline exceeded",
		},
		{
			name:   "a passed scenario has no block",
			result: &service.ScenarioResult{Scenario: deploy.Scenario, Outcome: service.OutcomePassed, Step: 3},
		},
		{
			name:   "a skipped scenario has no block",
			result: &service.ScenarioResult{Scenario: deploy.Scenario, Outcome: service.OutcomeSkipped, Reason: service.OutcomeReasonDrained, Err: errBoom},
		},
		{
			name:   "a scenario still running has no block",
			events: []service.Event{evStarted(deploy, 0), evStepStarted(deploy, 0, 0)},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Arrange
			table := tableOf(append([]service.Event{evRunStarted(deploy)}, tt.events...)...)
			if tt.result != nil {
				table = tableOfResult(resultOf([]service.PlannedScenario{deploy}, *tt.result))
			}
			f := newTableFormatter(table.rows)

			// Act
			got := f.errorBlock(table.rows[0])

			// Assert
			assert.Equal(t, tt.want, got)
		})
	}
}

func TestTableFormatterEntry(t *testing.T) {
	// Arrange
	deploy := tableScenario("deploy.feature", 12, "Deploys on tag", "db", "Given a", "When b", "Then c")
	table := tableOf(
		evRunStarted(deploy),
		evStarted(deploy, 0),
		evStepStarted(deploy, 0, 0),
		evStepFinished(deploy, 0, service.StepStatusFailed, errBoom, 0),
		evFinished(service.ScenarioResult{Scenario: deploy.Scenario, Outcome: service.OutcomeFailed, Step: 1, Duration: 5 * time.Second, Err: errBoom}, 5*time.Second),
	)
	f := newTableFormatter(table.rows)

	// Act
	got := f.entry(table.rows[0], epochPlus(time.Minute))

	// Assert
	assert.Equal(t, f.row(table.rows[0], epochPlus(time.Minute))+"\n"+f.errorBlock(table.rows[0]), got)
}

func TestFormatAge(t *testing.T) {
	tests := []struct {
		name string
		age  time.Duration
		want string
	}{
		{name: "seconds", age: 41 * time.Second, want: "41s"},
		{name: "none yet", age: 0, want: "0s"},
		{name: "minutes and seconds", age: 6*time.Minute + 19*time.Second, want: "6m19s"},
		{name: "whole minutes", age: 12 * time.Minute, want: "12m"},
		{name: "hours and minutes", age: time.Hour + 4*time.Minute, want: "1h4m"},
		{name: "no clock yet", age: -1, want: "-"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Act
			got := formatAge(tt.age)

			// Assert
			assert.Equal(t, tt.want, got)
		})
	}
}
