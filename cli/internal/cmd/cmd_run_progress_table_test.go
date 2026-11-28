package cmd

import (
	"errors"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"testing"
	"testing/synctest"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.uber.org/fx"
	"go.uber.org/zap/zapcore"

	"github.com/delfimarime/sauron/cli/internal/service"
)

var footerNumbers = regexp.MustCompile(`^(\d+)/(\d+) scenarios {3}(\d+) running, (\d+) pending {3}`)

// TestProgressTable folds the events as the run's tracker sends them, the StepStarted of the
// steps skipped after a failure included, and pins the rows and the footer drawn from them.
func TestProgressTable(t *testing.T) {
	health := tableScenario("smoke.feature", 3, "Answers on /health", "", "Given the service is up", "Then the health endpoint answers")
	deploy := tableScenario("deploy.feature", 12, "Deploys on tag", "db", "Given a tag is pushed", "When the pipeline runs", "Then the pipeline succeeds")
	rollback := tableScenario("rollback.feature", 8, "Rolls back a bad tag", "db", "Given a tag is pushed", "When the pipeline runs")
	publish := tableScenario("publish.feature", 44, "Publishes a snapshot", "", "Given a", "And b", "Then c")
	all := []service.PlannedScenario{health, deploy, rollback, publish}
	const (
		healthPending   = "Answers on /health     smoke.feature:3      <none>   Pending     0/2    -"
		deployPending   = "Deploys on tag         deploy.feature:12    db       Pending     0/3    -"
		rollbackPending = "Rolls back a bad tag   rollback.feature:8   db       Pending     0/2    -"
		publishPending  = "Publishes a snapshot   publish.feature:44   <none>   Pending     0/3    -"
	)
	sec := time.Second
	// deployFailsAtStep2 is the tracker's events of deploy failing at its second step: the
	// third still starts, and is skipped.
	deployFailsAtStep2 := []service.Event{
		evStarted(deploy, 0),
		evStepStarted(deploy, 0, 0), evStepFinished(deploy, 0, service.StepStatusPassed, nil, sec),
		evStepStarted(deploy, 1, sec), evStepFinished(deploy, 1, service.StepStatusFailed, errBoom, 2*sec),
		evStepStarted(deploy, 2, 2*sec), evStepFinished(deploy, 2, service.StepStatusSkipped, nil, 2*sec),
	}
	// rollbackSetupFails is the tracker's events of rollback's setup failing: every step starts,
	// and is skipped.
	rollbackSetupFails := []service.Event{
		evStarted(rollback, 0),
		evStepStarted(rollback, 0, 0), evStepFinished(rollback, 0, service.StepStatusSkipped, nil, 0),
		evStepStarted(rollback, 1, 0), evStepFinished(rollback, 1, service.StepStatusSkipped, nil, 0),
	}
	outcomes := []service.ScenarioResult{
		{Outcome: service.OutcomePassed, Step: 1},
		{Outcome: service.OutcomeFailed, Step: 1, Err: errBoom},
		{Outcome: service.OutcomeFailed, Reason: service.OutcomeReasonTimedOut, Step: 1, Err: errBoom},
		{Outcome: service.OutcomeErrored, Reason: service.OutcomeReasonUndefined, Step: 1, Err: service.ErrNotImplemented},
		{Outcome: service.OutcomeErrored, Step: 1, Err: errBoom},
		{Outcome: service.OutcomeErrored, Reason: service.OutcomeReasonNoSteps, Err: errBoom},
		{Outcome: service.OutcomeSkipped, Reason: service.OutcomeReasonCancelled, Err: errBoom},
		{Outcome: service.OutcomeSkipped, Reason: service.OutcomeReasonDrained, Err: errBoom},
	}
	var every []service.PlannedScenario
	var everyEvents []service.Event
	for i, o := range outcomes {
		s := tableScenario("x.feature", int64(i+1), "s"+strconv.Itoa(i), "", "Given step")
		every = append(every, s)
		o.Scenario = s.Scenario
		everyEvents = append(everyEvents, evFinished(o, time.Duration(i)*sec))
	}
	tests := []struct {
		name       string
		scenarios  []service.PlannedScenario
		events     []service.Event
		now        time.Duration
		want       []string
		wantFooter string
	}{
		{
			name:       "every scenario is pending after the run started",
			scenarios:  all,
			now:        12*time.Minute + 4*sec,
			want:       []string{healthPending, deployPending, rollbackPending, publishPending},
			wantFooter: "0/4 scenarios   0 running, 4 pending   12m04s",
		},
		{
			name:      "a waiting scenario still counts as pending",
			scenarios: all,
			events:    []service.Event{evWaiting(publish, sec)},
			now:       5 * sec,
			want: []string{
				healthPending, deployPending, rollbackPending,
				"Publishes a snapshot   publish.feature:44   <none>   Waiting     0/3    4s",
			},
			wantFooter: "0/4 scenarios   0 running, 4 pending   5s",
		},
		{
			name:      "a started scenario runs its first step at once",
			scenarios: all,
			events:    []service.Event{evStarted(health, sec)},
			now:       4 * sec,
			want: []string{
				"Answers on /health     smoke.feature:3      <none>   Running     1/2    3s",
				deployPending, rollbackPending, publishPending,
			},
			wantFooter: "0/4 scenarios   1 running, 3 pending   4s",
		},
		{
			name:      "a running scenario is at the step that started, 1-based",
			scenarios: all,
			events: []service.Event{
				evStarted(health, sec),
				evStepStarted(health, 0, sec),
				evStepFinished(health, 0, service.StepStatusPassed, nil, 2*sec),
				evStepStarted(health, 1, 2*sec),
				evStarted(deploy, 3*sec),
				evStepStarted(deploy, 0, 3*sec),
			},
			now: 4 * sec,
			want: []string{
				"Answers on /health     smoke.feature:3      <none>   Running     2/2    3s",
				"Deploys on tag         deploy.feature:12    db       Running     1/3    1s",
				rollbackPending, publishPending,
			},
			wantFooter: "0/4 scenarios   2 running, 2 pending   4s",
		},
		{
			name:      "the steps skipped after a failure leave STEP at the failed one",
			scenarios: all,
			events:    deployFailsAtStep2,
			now:       3 * sec,
			want: []string{
				healthPending,
				"Deploys on tag         deploy.feature:12    db       Running     2/3    3s",
				rollbackPending, publishPending,
			},
			wantFooter: "0/4 scenarios   1 running, 3 pending   3s",
		},
		{
			name:      "a finished scenario shows the step it stopped at",
			scenarios: all,
			events: append(slices.Clone(deployFailsAtStep2), evFinished(service.ScenarioResult{
				Scenario: deploy.Scenario, Outcome: service.OutcomeFailed, Step: 2, StepStatus: service.StepStatusFailed, Duration: 2 * sec, Err: errBoom,
			}, 2*sec)),
			now: 48 * sec,
			want: []string{
				healthPending,
				"Deploys on tag         deploy.feature:12    db       Failed      2/3    2s",
				rollbackPending, publishPending,
			},
			wantFooter: "1/4 scenarios   0 running, 3 pending   48s",
		},
		{
			name:      "a failed setup skips every step, and STEP stays at the first",
			scenarios: all,
			events:    rollbackSetupFails,
			now:       sec,
			want: []string{
				healthPending, deployPending,
				"Rolls back a bad tag   rollback.feature:8   db       Running     1/2    1s",
				publishPending,
			},
			wantFooter: "0/4 scenarios   1 running, 3 pending   1s",
		},
		{
			name:      "a failed setup finishes at no step",
			scenarios: all,
			events: append(slices.Clone(rollbackSetupFails), evFinished(service.ScenarioResult{
				Scenario: rollback.Scenario, Outcome: service.OutcomeFailed, Err: errBoom,
			}, 0)),
			now: sec,
			want: []string{
				healthPending, deployPending,
				"Rolls back a bad tag   rollback.feature:8   db       Failed      0/2    0s",
				publishPending,
			},
			wantFooter: "1/4 scenarios   0 running, 3 pending   1s",
		},
		{
			name:      "every outcome and reason has its status",
			scenarios: every,
			events:    everyEvents,
			now:       12*time.Minute + 4*sec,
			want: []string{
				"s0     x.feature:1   <none>   Passed      1/1    0s",
				"s1     x.feature:2   <none>   Failed      1/1    0s",
				"s2     x.feature:3   <none>   TimedOut    1/1    0s",
				"s3     x.feature:4   <none>   Undefined   1/1    0s",
				"s4     x.feature:5   <none>   Errored     1/1    0s",
				"s5     x.feature:6   <none>   Errored     0/1    -",
				"s6     x.feature:7   <none>   Skipped     0/1    -",
				"s7     x.feature:8   <none>   Skipped     0/1    -",
			},
			wantFooter: "8/8 scenarios   0 running, 0 pending   12m04s",
		},
		{
			name:      "a scenario skipped before it started finishes without ScenarioStarted",
			scenarios: all,
			events: []service.Event{
				evFinished(service.ScenarioResult{Scenario: publish.Scenario, Outcome: service.OutcomeSkipped, Reason: service.OutcomeReasonDrained}, sec),
			},
			now: 2 * sec,
			want: []string{
				healthPending, deployPending, rollbackPending,
				"Publishes a snapshot   publish.feature:44   <none>   Skipped     0/3    -",
			},
			wantFooter: "1/4 scenarios   0 running, 3 pending   2s",
		},
		{
			name:      "draining counts what will be skipped",
			scenarios: all,
			events: []service.Event{
				evStarted(health, 0),
				evWaiting(rollback, sec),
				evDraining(2 * sec),
			},
			now: 3 * sec,
			want: []string{
				"Answers on /health     smoke.feature:3      <none>   Running     1/2    3s",
				deployPending,
				"Rolls back a bad tag   rollback.feature:8   db       Waiting     0/2    2s",
				publishPending,
			},
			wantFooter: "draining: 1 running, 3 will be skipped (Ctrl-C again to cancel)",
		},
		{
			name:      "draining with nothing left is the plain footer",
			scenarios: []service.PlannedScenario{health},
			events: []service.Event{
				evStarted(health, 0),
				evDraining(sec),
				evFinished(service.ScenarioResult{Scenario: health.Scenario, Outcome: service.OutcomePassed, Step: 2, Duration: 2 * sec}, 2*sec),
			},
			now:        3 * sec,
			want:       []string{"Answers on /health   smoke.feature:3   <none>   Passed      2/2    2s"},
			wantFooter: "1/1 scenarios   0 running, 0 pending   3s",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Arrange
			table := newProgressTable()
			table.apply(evRunStarted(tt.scenarios...))
			footers := []string{table.footer(epochPlus(0))}

			// Act
			for _, e := range tt.events {
				table.apply(e)
				footers = append(footers, table.footer(epochPlus(tt.now)))
			}

			// Assert
			f := newTableFormatter(table.rows)
			got := make([]string, 0, len(table.rows))
			for _, r := range table.rows {
				got = append(got, f.row(r, epochPlus(tt.now)))
			}
			assert.Equal(t, tt.want, got)
			assert.Equal(t, tt.wantFooter, table.footer(epochPlus(tt.now)))
			for _, footer := range footers {
				m := footerNumbers.FindStringSubmatch(footer)
				if m == nil {
					continue
				}
				n := func(i int) int { v, _ := strconv.Atoi(m[i]); return v }
				assert.Equal(t, n(2), n(1)+n(3)+n(4), "the numbers of %q sum to the total", footer)
			}
		})
	}
}

func TestTableOfResult(t *testing.T) {
	// Arrange
	deploys := tableScenario("collections/smoke/a.feature", 3, "deploys", "db", "Given a", "Then b")
	waits := tableScenario("collections/smoke/a.feature", 9, "waits", "", "Given a", "When b", "Then c")
	unfinished := tableScenario("collections/smoke/a.feature", 12, "never finished", "db", "Given a")
	other := tableScenario("collections/smoke/b.feature", 5, "rolls back", "", "Given a")
	result := resultOf([]service.PlannedScenario{deploys, waits, unfinished, other},
		service.ScenarioResult{Scenario: deploys.Scenario, Outcome: service.OutcomePassed, Step: 2, Duration: 48 * time.Second},
		service.ScenarioResult{Scenario: waits.Scenario, Outcome: service.OutcomeErrored, Reason: service.OutcomeReasonUndefined, Step: 2, Duration: 3 * time.Second, Err: errors.New("x")},
		service.ScenarioResult{Scenario: other.Scenario, Outcome: service.OutcomeSkipped, Reason: service.OutcomeReasonDrained},
	)

	// Act
	table := tableOfResult(result)

	// Assert
	f := newTableFormatter(table.rows)
	var got []string
	for _, r := range table.rows {
		got = append(got, f.row(r, time.Time{}))
	}
	assert.Equal(t, []string{
		"deploys      collections/smoke/a.feature:3   db       Passed      2/2    48s",
		"waits        collections/smoke/a.feature:9   <none>   Undefined   2/3    3s",
		"rolls back   collections/smoke/b.feature:5   <none>   Skipped     0/1    -",
	}, got, "the finished scenarios in the order planned, each in its planned group")
	assert.Equal(t, "3/3 scenarios   1 passed, 1 errored, 1 skipped   12m04s", table.totals(12*time.Minute+4*time.Second))
}

func TestProgressTableTotals(t *testing.T) {
	tests := []struct {
		name    string
		results []service.Outcome
		elapsed time.Duration
		want    string
	}{
		{name: "one outcome", results: []service.Outcome{service.OutcomePassed}, elapsed: 48 * time.Second, want: "1/1 scenarios   1 passed   48s"},
		{
			name:    "the four outcomes in order, none of zero",
			results: []service.Outcome{service.OutcomeSkipped, service.OutcomeFailed, service.OutcomePassed, service.OutcomeErrored, service.OutcomePassed},
			elapsed: 31*time.Minute + 12*time.Second,
			want:    "5/5 scenarios   2 passed, 1 failed, 1 errored, 1 skipped   31m12s",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Arrange
			var planned []service.PlannedScenario
			var results []service.ScenarioResult
			for i, o := range tt.results {
				p := tableScenario("x.feature", int64(i+1), "s", "", "Given a")
				planned = append(planned, p)
				results = append(results, service.ScenarioResult{Scenario: p.Scenario, Outcome: o})
			}
			table := tableOfResult(resultOf(planned, results...))

			// Act
			got := table.totals(tt.elapsed)

			// Assert
			assert.Equal(t, tt.want, got)
		})
	}
}

func TestNewProgressTableMonitorMode(t *testing.T) {
	health := tableScenario("smoke.feature", 3, "Answers on /health", "", "Given the service is up")
	terminal := func() (int, int) { return 120, 40 }
	interactive := func(t *testing.T) {
		unsetenv(t, "CI")
		t.Setenv("TERM", "xterm-256color")
	}
	tests := []struct {
		name     string
		mode     string
		terminal func() (width, height int)
		setup    func(t *testing.T)
		wantLive bool
	}{
		{name: "auto is live on a terminal", mode: progressAuto, terminal: terminal, setup: interactive, wantLive: true},
		{name: "auto is append when stderr is no terminal", mode: progressAuto, setup: interactive},
		{name: "auto is append when CI is set", mode: progressAuto, terminal: terminal, setup: func(t *testing.T) {
			t.Setenv("CI", "true")
			t.Setenv("TERM", "xterm-256color")
		}},
		{name: "auto is append when TERM is dumb", mode: progressAuto, terminal: terminal, setup: func(t *testing.T) {
			unsetenv(t, "CI")
			t.Setenv("TERM", "dumb")
		}},
		{name: "live is live on a terminal", mode: progressLive, terminal: terminal, setup: interactive, wantLive: true},
		{name: "live falls back to append when stderr is no terminal", mode: progressLive, setup: interactive},
		{name: "live falls back to append when CI is set", mode: progressLive, terminal: terminal, setup: func(t *testing.T) {
			t.Setenv("CI", "true")
			t.Setenv("TERM", "xterm-256color")
		}},
		{name: "append is append on a terminal", mode: progressAppend, terminal: terminal, setup: interactive},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			tt.setup(t)
			synctest.Test(t, func(t *testing.T) {
				// Arrange
				out := &syncBuffer{}

				// Act
				m, err := newProgressTableMonitor(tt.mode, out, tt.terminal)
				require.NoError(t, err)
				m.Notify(evRunStarted(health))
				m.Notify(evStarted(health, 0))
				m.Notify(service.RunFinished{At: epoch})

				// Assert
				require.NoError(t, m.Close())
				assert.Contains(t, out.String(), "Answers on /health")
				assert.Equal(t, tt.wantLive, strings.Contains(out.String(), "\x1b["), "only the live mode moves the cursor")
			})
		})
	}
}

// unsetenv unsets name for the test, and restores it after.
func unsetenv(t *testing.T, name string) {
	t.Helper()
	t.Setenv(name, "")
	require.NoError(t, os.Unsetenv(name))
}

func TestTerminalSize(t *testing.T) {
	file, err := os.Create(filepath.Join(t.TempDir(), "stderr"))
	require.NoError(t, err)
	t.Cleanup(func() { _ = file.Close() })
	tests := []struct {
		name string
		w    io.Writer
	}{
		{name: "a writer that is no file is no terminal", w: &strings.Builder{}},
		{name: "a file that is no terminal is no terminal", w: file},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Act
			size := terminalSize(tt.w)

			// Assert
			assert.Nil(t, size)
		})
	}
}

func TestLogsAboveTable(t *testing.T) {
	const logLine = "a log line\n"
	tests := []struct {
		name     string
		mode     string
		wantOut  string
		wantLogs string
	}{
		{name: "the live table takes the logger's writer", mode: progressLive, wantOut: logLine},
		{name: "the appended table leaves the logger's writer alone", mode: progressAppend, wantLogs: logLine},
		{name: "no table leaves the logger's writer alone", mode: progressNone, wantLogs: logLine},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Arrange
			unsetenv(t, "CI")
			t.Setenv("TERM", "xterm-256color")
			out, logs := &syncBuffer{}, &syncBuffer{}
			monitor, err := newProgressTableMonitor(tt.mode, out, func() (int, int) { return 120, 40 })
			require.NoError(t, err)
			var writer zapcore.WriteSyncer

			// Act
			app := fx.New(
				fx.NopLogger,
				fx.Supply(fx.Annotate(zapcore.AddSync(logs), fx.As(new(zapcore.WriteSyncer)))),
				fx.Options(logsAboveTable(monitor)...),
				fx.Populate(&writer),
			)
			require.NoError(t, app.Err())
			_, writeErr := writer.Write([]byte(logLine))

			// Assert
			require.NoError(t, writeErr)
			assert.Equal(t, tt.wantOut, out.String())
			assert.Equal(t, tt.wantLogs, logs.String())
		})
	}
}
