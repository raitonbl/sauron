package cmd

import (
	"bytes"
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"testing/synctest"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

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

func TestTableFormatterWideCharacters(t *testing.T) {
	// Arrange
	table := tableOf(evRunStarted(
		tableScenario("deploy.feature", 12, "デプロイ on tag", "db", "Given a"),
		tableScenario("smoke.feature", 3, "Answers on /health", "", "Given a"),
	))
	f := newTableFormatter(table.rows)
	header := f.header()
	feature := columns(header[:strings.Index(header, "FEATURE")])

	for _, row := range table.rows {
		// Act
		line := f.row(row, epoch)

		// Assert
		assert.Equal(t, feature, columns(line[:strings.Index(line, row.scenario.Source.Path)]), "FEATURE starts at the same terminal column")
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

func TestAppendingTableRendererSilence(t *testing.T) {
	a := tableScenario("a.feature", 1, "a", "", "Given a")
	b := tableScenario("b.feature", 1, "b", "", "Given b")
	c := tableScenario("c.feature", 1, "c", "", "Given c")
	d := tableScenario("d.feature", 1, "d", "", "Given d")
	s := time.Second
	const (
		rowA = "a      a.feature:1   <none>   Running     1/1    0s\n"
		rowB = "b      b.feature:1   <none>   Running     1/1    0s\n"
		rowC = "c      c.feature:1   <none>   Running     1/1    0s\n"
		rowD = "d      d.feature:1   <none>   Running     1/1    0s\n"
	)
	// The first frame, written at the run's start, is left out of want.
	tests := []struct {
		name   string
		events []service.Event
		wait   time.Duration
		want   string
	}{
		{
			name:   "no footer before 60s of silence",
			events: []service.Event{evStarted(a, 0)},
			wait:   59*s + s/2,
			want:   rowA,
		},
		{
			name:   "a footer after 60s of silence",
			events: []service.Event{evStarted(a, 0)},
			wait:   60*s + s/2,
			want:   rowA + "0/4 scenarios   1 running, 3 pending   1m00s\n",
		},
		{
			name:   "a footer after each 60s of silence",
			events: []service.Event{evStarted(a, 0)},
			wait:   150 * s,
			want:   rowA + "0/4 scenarios   1 running, 3 pending   1m00s\n" + "0/4 scenarios   1 running, 3 pending   2m00s\n",
		},
		{
			name:   "no footer while rows keep coming",
			events: []service.Event{evStarted(a, 0), evStarted(b, 50*s), evStarted(c, 100*s), evStarted(d, 150*s)},
			wait:   200 * s,
			want:   rowA + rowB + rowC + rowD,
		},
		{
			name:   "the silence counts from the last line written",
			events: []service.Event{evStarted(a, 0), evStarted(b, 50*s)},
			wait:   110*s + s/2,
			want:   rowA + rowB + "0/4 scenarios   2 running, 2 pending   1m50s\n",
		},
		{
			name: "the footer of a finished scenario ends a silence",
			events: []service.Event{
				evStarted(a, 0),
				evFinished(service.ScenarioResult{Scenario: a.Scenario, Outcome: service.OutcomePassed, Step: 1, StepStatus: service.StepStatusPassed, Duration: 30 * s}, 30*s),
			},
			wait: 90*s + s/2,
			want: rowA +
				"a      a.feature:1   <none>   Passed      1/1    30s\n" +
				"1/4 scenarios   0 running, 3 pending   30s\n" +
				"1/4 scenarios   0 running, 3 pending   1m30s\n",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				// Arrange
				start := time.Now()
				out := &syncBuffer{}
				r := newAppendingTableRenderer(out)
				table := newProgressTable()
				play(r, table, start, evRunStarted(a, b, c, d))
				out.Reset()

				// Act
				play(r, table, start, tt.events...)
				time.Sleep(time.Until(start.Add(tt.wait)))
				synctest.Wait()
				got := out.String()
				err := r.Close()
				time.Sleep(2 * time.Minute)
				synctest.Wait()

				// Assert
				require.NoError(t, err)
				assert.Equal(t, tt.want, got)
				assert.Equal(t, got, out.String(), "nothing is written after Close")
			})
		})
	}
}

func TestAppendingTableRendererWriteError(t *testing.T) {
	a := tableScenario("a.feature", 1, "a", "", "Given a")
	tests := []struct {
		name    string
		wait    time.Duration
		wantErr error
		wantMsg string
	}{
		{name: "a failed write stops the footers of silence", wait: 3 * time.Minute, wantErr: errWrite, wantMsg: "write progress"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				// Arrange
				out, _ := newWriter(t, errWrite)
				r := newAppendingTableRenderer(out)
				play(r, newProgressTable(), time.Now(), evRunStarted(a))

				// Act
				time.Sleep(tt.wait)
				synctest.Wait()
				err := r.Close()

				// Assert
				require.ErrorIs(t, err, tt.wantErr)
				assert.ErrorContains(t, err, tt.wantMsg)
			})
		})
	}
}

func TestLiveTableRenderer(t *testing.T) {
	errPipeline := errors.New("gitlab: pipeline 123: failed")
	health := tableScenario("smoke.feature", 3, "Answers on /health", "", "Given the service is up", "Then the health endpoint answers")
	deploy := tableScenario("deploy.feature", 12, "Deploys on tag", "db", "Given a tag is pushed", "When the pipeline runs", "Then the pipeline succeeds")
	release := tableScenario("release.feature", 5, "Tags the release", "", "Given a tag")
	rollback := tableScenario("rollback.feature", 8, "Rolls back a bad tag", "", "Given a tag is pushed", "When the pipeline runs")
	publish := tableScenario("publish.feature", 44, "Publishes a snapshot", "", "Given a snapshot is built")
	notify := tableScenario("notify.feature", 9, "Notifies the channel", "", "Given a message")
	cache := tableScenario("cache.feature", 2, "Cleans the cache", "", "Given a cache")
	wide := tableScenario("zh.feature", 4, "部署标签并回滚失败的发布", "", "假如推送了一个标签")
	ms := time.Millisecond
	running := []service.Event{
		evRunStarted(health, release, publish, notify, cache),
		evStarted(health, 500*ms), evStarted(release, 500*ms), evStarted(publish, 500*ms), evWaiting(notify, 500*ms),
	}
	runningOnly := []service.Event{
		evRunStarted(health, release, publish),
		evStarted(health, 500*ms), evStarted(release, 500*ms), evStarted(publish, 500*ms),
	}
	// Events at half seconds never meet a tick, which comes at whole seconds after the first draw.
	events := []service.Event{
		evRunStarted(health, deploy, release, rollback, publish, notify, cache),
		evStarted(health, 500*ms),
		evStepStarted(health, 0, 500*ms),
		evStarted(deploy, 500*ms),
		evStepStarted(deploy, 0, 500*ms),
		evWaiting(publish, 1500*ms),
		evStarted(rollback, 2500*ms),
		evStepStarted(rollback, 0, 2500*ms),
		evStepFinished(rollback, 0, service.StepStatusPassed, nil, 4500*ms),
		evStepStarted(rollback, 1, 4500*ms),
		evStepFinished(health, 0, service.StepStatusPassed, nil, 5500*ms),
		evStepStarted(health, 1, 5500*ms),
		evStepFinished(health, 1, service.StepStatusPassed, nil, 9500*ms),
		evFinished(service.ScenarioResult{Scenario: health.Scenario, Outcome: service.OutcomePassed, Step: 2, StepStatus: service.StepStatusPassed, Duration: 9 * time.Second}, 9500*ms),
		evStepFinished(deploy, 0, service.StepStatusPassed, nil, 19500*ms),
		evStepStarted(deploy, 1, 19500*ms),
		evStepFinished(deploy, 1, service.StepStatusFailed, errPipeline, 29500*ms),
		evStepStarted(deploy, 2, 29500*ms),
		evStepFinished(deploy, 2, service.StepStatusSkipped, nil, 29500*ms),
		evFinished(service.ScenarioResult{Scenario: deploy.Scenario, Outcome: service.OutcomeFailed, Step: 2, StepStatus: service.StepStatusFailed, Duration: 29 * time.Second, Err: errPipeline}, 29500*ms),
	}
	// Each golden is the frame of the last event alone. A frame erases the region drawn before
	// it, writes the rows that finished since to the scrollback, then draws the region: the
	// header, the rows still to finish, running and waiting ones before pending ones, and the
	// footer. The region keeps one line of the terminal free. When it is short, pending rows give
	// way, then running rows, then the header, and a line counts the hidden rows; the footer and,
	// while a row is hidden, that line never give way. When the terminal is narrow, NAME gives up
	// what the columns and the widest AGE (6) lack, down to its header's width, and cuts its cells
	// with "…"; then each line of the region is cut at the terminal's width.
	tests := []struct {
		name          string
		width, height int
		events        []service.Event
		golden        string
	}{
		{name: "the first frame draws the header in the region and lists every scenario", width: 120, height: 40, events: events[:1], golden: "live_table_renderer_first.golden"},
		{name: "a finished row leaves the region with its error block, above the header", width: 120, height: 40, events: events, golden: "live_table_renderer_wide.golden"},
		{name: "a narrow terminal shrinks NAME first", width: 66, height: 40, events: events, golden: "live_table_renderer_narrow.golden"},
		{name: "a narrower terminal then cuts each line of the region at its width, not the scrollback's", width: 50, height: 40, events: events, golden: "live_table_renderer_narrower.golden"},
		{name: "a wide character takes two columns of the terminal's width", width: 40, height: 40, events: []service.Event{evRunStarted(wide, health), evStarted(wide, 500*ms)}, golden: "live_table_renderer_wide_characters.golden"},
		{name: "a short terminal hides the pending rows first and counts them", width: 120, height: 6, events: events, golden: "live_table_renderer_short.golden"},
		{name: "a short terminal that hides running rows counts the hidden rows as the footer does", width: 120, height: 5, events: running, golden: "live_table_renderer_short_running.golden"},
		{name: "a hidden-rows line leaves out the part that is zero", width: 120, height: 5, events: runningOnly, golden: "live_table_renderer_short_running_only.golden"},
		{name: "a terminal with no room for a running row keeps the header, the hidden-rows line and the footer", width: 120, height: 4, events: events, golden: "live_table_renderer_no_running_row.golden"},
		{name: "a terminal too short for the header keeps the hidden-rows line and the footer", width: 120, height: 3, events: events, golden: "live_table_renderer_too_short.golden"},
		{name: "a terminal with no room but for the footer keeps the footer alone", width: 120, height: 2, events: events, golden: "live_table_renderer_footer_only.golden"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				// Arrange
				start := time.Now()
				out := &syncBuffer{}
				r := newLiveTableRenderer(out, func() (int, int) { return tt.width, tt.height })
				table := newProgressTable()
				last := len(tt.events) - 1
				play(r, table, start, tt.events[:last]...)
				synctest.Wait()
				out.Reset()

				// Act
				play(r, table, start, tt.events[last])
				frame := out.String()
				err := r.Close()

				// Assert
				require.NoError(t, err)
				want, readErr := os.ReadFile(filepath.Join("testdata", tt.golden))
				require.NoError(t, readErr)
				assert.Equal(t, string(want), visibleEscapes(frame))
			})
		})
	}
}

func TestLiveTableRendererTicks(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		// Arrange
		health := tableScenario("smoke.feature", 3, "Answers on /health", "", "Given the service is up", "Then the health endpoint answers")
		out := &syncBuffer{}
		r := newLiveTableRenderer(out, func() (int, int) { return 120, 40 })
		table := newProgressTable()
		// Nothing ticks before the first draw: a renderer built for a run that never starts
		// leaves no goroutine.
		time.Sleep(1500 * time.Millisecond)
		play(r, table, time.Now(), evRunStarted(health), evStarted(health, 0))

		// Act
		time.Sleep(2200 * time.Millisecond)
		synctest.Wait()
		err := r.Close()
		play(r, table, time.Now(), evStepStarted(health, 0, 0))
		time.Sleep(3 * time.Second)
		synctest.Wait()

		// Assert
		require.NoError(t, err)
		want, readErr := os.ReadFile(filepath.Join("testdata", "live_table_renderer_ticks.golden"))
		require.NoError(t, readErr)
		assert.Equal(t, string(want), visibleEscapes(out.String()), "AGE and the footer advance each second; Close erases the region and stops the ticker; a draw after Close writes nothing")
	})
}

func TestLiveTableRendererLogLine(t *testing.T) {
	health := tableScenario("smoke.feature", 3, "Answers on /health", "", "Given the service is up", "Then the health endpoint answers")
	const (
		logLine = `{"log.level":"warn","message":"retrying"}` + "\n"
		region  = "NAME                 FEATURE           GROUP    STATUS      STEP   AGE\n" +
			"Answers on /health   smoke.feature:3   <none>   Running     1/2    0s\n" +
			"0/1 scenarios   1 running, 0 pending   0s\n"
	)
	tests := []struct {
		name  string
		setup func(r *liveTableRenderer, table *progressTable, start time.Time)
		want  string
	}{
		{
			name: "a log line erases the region, prints and redraws it",
			setup: func(r *liveTableRenderer, table *progressTable, start time.Time) {
				play(r, table, start, evRunStarted(health), evStarted(health, 0))
			},
			want: "^[[3A^[[J" + logLine + region,
		},
		{
			name:  "a log line before the first frame is written as it is",
			setup: func(*liveTableRenderer, *progressTable, time.Time) {},
			want:  logLine,
		},
		{
			name: "a log line after Close is written as it is",
			setup: func(r *liveTableRenderer, table *progressTable, start time.Time) {
				play(r, table, start, evRunStarted(health), evStarted(health, 0))
				_ = r.Close()
			},
			want: logLine,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				// Arrange
				out := &syncBuffer{}
				r := newLiveTableRenderer(out, func() (int, int) { return 120, 40 })
				tt.setup(r, newProgressTable(), time.Now())
				out.Reset()

				// Act
				n, err := r.Write([]byte(logLine))

				// Assert
				require.NoError(t, err)
				assert.Equal(t, len(logLine), n)
				assert.Equal(t, tt.want, visibleEscapes(out.String()))
				_ = r.Close()
			})
		})
	}
}

func TestLiveTableRendererWriteError(t *testing.T) {
	health := tableScenario("smoke.feature", 3, "Answers on /health", "", "Given the service is up")
	tests := []struct {
		name    string
		act     func(r *liveTableRenderer) error
		wantErr error
		wantMsg string
	}{
		{
			name: "a frame that cannot be written fails Close",
			act: func(r *liveTableRenderer) error {
				play(r, newProgressTable(), time.Now(), evRunStarted(health), evStarted(health, 0))
				return r.Close()
			},
			wantErr: errWrite, wantMsg: "write progress",
		},
		{
			name: "a log line that cannot be written fails its write",
			act: func(r *liveTableRenderer) error {
				_, err := r.Write([]byte("a log line\n"))
				_ = r.Close()
				return err
			},
			wantErr: errWrite, wantMsg: "write log",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				// Arrange
				out, _ := newWriter(t, errWrite)
				r := newLiveTableRenderer(out, func() (int, int) { return 120, 40 })

				// Act
				err := tt.act(r)

				// Assert
				require.ErrorIs(t, err, tt.wantErr)
				assert.ErrorContains(t, err, tt.wantMsg)
			})
		})
	}
}

// play applies each event to the table at its time and draws, as the monitor does. The events
// are made at epoch plus an offset; they are moved to start plus that offset, and the bubble's
// clock to it first, so the renderer's clock and the events' agree and the ticker draws in between.
func play(r progressTableRenderer, table *progressTable, start time.Time, events ...service.Event) {
	for _, e := range events {
		e, at := inBubble(e, start)
		time.Sleep(time.Until(at))
		table.apply(e)
		r.draw(table)
	}
}

func inBubble(e service.Event, start time.Time) (service.Event, time.Time) {
	move := func(at time.Time) time.Time { return start.Add(at.Sub(epoch)) }
	switch e := e.(type) {
	case service.RunStarted:
		e.At = move(e.At)
		return e, e.At
	case service.ScenarioWaiting:
		e.At = move(e.At)
		return e, e.At
	case service.ScenarioStarted:
		e.At = move(e.At)
		return e, e.At
	case service.StepStarted:
		e.At = move(e.At)
		return e, e.At
	case service.StepFinished:
		e.At = move(e.At)
		return e, e.At
	case service.ScenarioFinished:
		e.At = move(e.At)
		return e, e.At
	case service.RunDraining:
		e.At = move(e.At)
		return e, e.At
	case service.RunFinished:
		e.At = move(e.At)
		return e, e.At
	}
	panic("inBubble: unknown event")
}

// visibleEscapes shows the escape byte as ^[, so a golden reads as text.
func visibleEscapes(s string) string {
	return strings.ReplaceAll(s, "\x1b", "^[")
}

// syncBuffer is written by the renderer's ticker while the test reads it.
type syncBuffer struct {
	mu sync.Mutex
	b  bytes.Buffer
}

func (s *syncBuffer) Write(p []byte) (int, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.b.Write(p)
}

func (s *syncBuffer) String() string {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.b.String()
}

func (s *syncBuffer) Reset() {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.b.Reset()
}
