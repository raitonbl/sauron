package cmd

import (
	"fmt"
	"io"
	"os"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"

	"go.uber.org/fx"
	"go.uber.org/zap/zapcore"
	"golang.org/x/term"

	"github.com/delfimarime/sauron/cli/internal/service"
)

// The STATUS column's labels.
const (
	statusPending   = "Pending"
	statusWaiting   = "Waiting"
	statusRunning   = "Running"
	statusPassed    = "Passed"
	statusFailed    = "Failed"
	statusErrored   = "Errored"
	statusSkipped   = "Skipped"
	statusCancelled = "Cancelled"
	statusUndefined = "Undefined"
	statusTimedOut  = "TimedOut"
)

// progressRow is a scenario's row. step is 1-based: the running step, or the one the scenario
// stopped at once finished. A started scenario runs its first step at once, its setup included.
type progressRow struct {
	scenario service.Scenario
	group    string
	keywords []string
	status   string
	step     int
	steps    int
	// stopped is set once a step did not pass: the steps godog then skips still start, and none
	// is the running step.
	stopped bool

	outcome service.Outcome
	// result is the finished scenario's.
	result service.ScenarioResult
	// since is when the scenario began to wait or to run.
	since    time.Time
	started  bool
	duration time.Duration
}

func newProgressRow(p service.PlannedScenario) *progressRow {
	return &progressRow{scenario: p.Scenario, group: p.Group, keywords: p.Keywords, status: statusPending, steps: len(p.Scenario.Steps)}
}

func (r *progressRow) finished() bool { return r.outcome != "" }

func (r *progressRow) finish(res service.ScenarioResult) {
	r.status = statusOf(res)
	r.outcome = res.Outcome
	r.step = res.Step
	r.result = res
	r.duration = res.Duration
	r.started = r.started || res.Step > 0 || res.Duration > 0
}

func statusOf(res service.ScenarioResult) string {
	switch {
	case res.Outcome == service.OutcomePassed:
		return statusPassed
	case res.Outcome == service.OutcomeSkipped:
		return statusSkipped
	case res.Outcome == service.OutcomeCancelled:
		return statusCancelled
	case res.Outcome == service.OutcomeFailed && res.Reason == service.OutcomeReasonTimedOut:
		return statusTimedOut
	case res.Outcome == service.OutcomeFailed:
		return statusFailed
	case res.Reason == service.OutcomeReasonUndefined:
		return statusUndefined
	default:
		return statusErrored
	}
}

// progressTable is the state of a run's scenarios, one row each in the order written, folded
// from the run's events.
type progressTable struct {
	rows       []*progressRow
	byLocation map[string]*progressRow
	start      time.Time
	last       time.Time
	draining   bool
}

func newProgressTable() *progressTable {
	return &progressTable{byLocation: map[string]*progressRow{}}
}

// tableOfResult is the table of a run's result: its finished scenarios in the order planned,
// with no clock.
func tableOfResult(result *service.ExecutionResult) *progressTable {
	t := newProgressTable()
	for _, p := range result.Planned {
		t.add(p)
	}
	for _, res := range result.Results {
		if r := t.byLocation[res.Scenario.Location()]; r != nil {
			r.finish(res)
		}
	}
	t.rows = slices.DeleteFunc(t.rows, func(r *progressRow) bool { return !r.finished() })
	return t
}

func (t *progressTable) add(p service.PlannedScenario) {
	r := newProgressRow(p)
	t.rows = append(t.rows, r)
	t.byLocation[p.Scenario.Location()] = r
}

func (t *progressTable) apply(e service.Event) {
	switch e := e.(type) {
	case service.RunStarted:
		t.start, t.last = e.At, e.At
		for _, p := range e.Scenarios {
			t.add(p)
		}
	case service.ScenarioWaiting:
		t.last = e.At
		if r := t.byLocation[e.Scenario.Location()]; r != nil {
			r.status, r.since = statusWaiting, e.At
		}
	case service.ScenarioStarted:
		t.last = e.At
		if r := t.byLocation[e.Scenario.Location()]; r != nil {
			r.status, r.since, r.started, r.step = statusRunning, e.At, true, min(1, r.steps)
		}
	case service.StepStarted:
		t.last = e.At
		if r := t.byLocation[e.Scenario.Location()]; r != nil && !r.stopped {
			r.step = e.Index + 1
		}
	case service.StepFinished:
		t.last = e.At
		if r := t.byLocation[e.Scenario.Location()]; r != nil && e.Status != service.StepStatusPassed {
			r.stopped = true
		}
	case service.ScenarioFinished:
		t.last = e.At
		if r := t.byLocation[e.Result.Scenario.Location()]; r != nil {
			r.finish(e.Result)
		}
	case service.RunDraining:
		t.last, t.draining = e.At, true
	case service.RunFinished:
		t.last = e.At
	}
}

// counts are the finished, running and still to run rows, a waiting one included.
func (t *progressTable) counts() (finished, running, pending int) {
	for _, r := range t.rows {
		switch {
		case r.finished():
			finished++
		case r.status == statusRunning:
			running++
		default:
			pending++
		}
	}
	return finished, running, pending
}

// footer is the line under the table. The three numbers after the first always sum to the total.
func (t *progressTable) footer(now time.Time) string {
	finished, running, pending := t.counts()
	if t.draining && running+pending > 0 {
		return fmt.Sprintf("draining: %d running, %d will be skipped (Ctrl-C again to cancel)", running, pending)
	}
	return fmt.Sprintf("%d/%d scenarios   %d running, %d pending   %s", finished, len(t.rows), running, pending, formatElapsed(now.Sub(t.start)))
}

// totals is the line that ends the final table: the outcomes of the finished scenarios, none
// of zero.
func (t *progressTable) totals(elapsed time.Duration) string {
	finished, _, _ := t.counts()
	parts := []string{fmt.Sprintf("%d/%d scenarios", finished, len(t.rows))}
	var outcomes []string
	for _, o := range []service.Outcome{service.OutcomePassed, service.OutcomeFailed, service.OutcomeErrored, service.OutcomeSkipped, service.OutcomeCancelled} {
		n := 0
		for _, r := range t.rows {
			if r.outcome == o {
				n++
			}
		}
		if n > 0 {
			outcomes = append(outcomes, strconv.Itoa(n)+" "+string(o))
		}
	}
	if len(outcomes) > 0 {
		parts = append(parts, strings.Join(outcomes, ", "))
	}
	return strings.Join(append(parts, formatElapsed(elapsed)), "   ")
}

// failures are the rows of the scenarios that failed or errored.
func (t *progressTable) failures() []*progressRow {
	var failed []*progressRow
	for _, r := range t.rows {
		if r.outcome == service.OutcomeFailed || r.outcome == service.OutcomeErrored {
			failed = append(failed, r)
		}
	}
	return failed
}

const (
	progressAuto   = "auto"
	progressLive   = "live"
	progressAppend = "append"
	progressNone   = "none"
)

type progressTableRenderer interface {
	draw(t *progressTable)
	Close() error
}

// progressTableMonitor folds a run's events into a table and draws it after each one. The run
// delivers the events one at a time.
type progressTableMonitor struct {
	table    *progressTable
	renderer progressTableRenderer
	once     sync.Once
	err      error
}

// newProgressTableMonitor is nil for --progress none: no monitor is passed. terminal is stderr's
// size, nil when stderr is no terminal; live then falls back to append, silently.
func newProgressTableMonitor(mode string, stderr io.Writer, terminal func() (width, height int)) (*progressTableMonitor, error) {
	var renderer progressTableRenderer
	switch mode {
	case progressNone:
		return nil, nil
	case progressAuto, progressLive:
		if canRedraw(terminal) {
			renderer = newLiveTableRenderer(stderr, terminal)
		} else {
			renderer = newAppendingTableRenderer(stderr)
		}
	case progressAppend:
		renderer = newAppendingTableRenderer(stderr)
	default:
		return nil, fmt.Errorf("--progress %q is not %s, %s, %s or %s", mode, progressAuto, progressLive, progressAppend, progressNone)
	}
	return &progressTableMonitor{table: newProgressTable(), renderer: renderer}, nil
}

// canRedraw is true when the table can be drawn in place: on a terminal that moves its cursor,
// outside CI.
func canRedraw(terminal func() (width, height int)) bool {
	return terminal != nil && os.Getenv("CI") == "" && os.Getenv("TERM") != "dumb"
}

func (m *progressTableMonitor) Notify(e service.Event) {
	m.table.apply(e)
	m.renderer.draw(m.table)
	if _, ok := e.(service.RunFinished); ok {
		_ = m.Close()
	}
}

// Close ends the drawing, once: the run's end does it, so nothing is drawn after the final
// table is printed. It is safe on a nil monitor.
func (m *progressTableMonitor) Close() error {
	if m == nil {
		return nil
	}
	m.once.Do(func() { m.err = m.renderer.Close() })
	return m.err
}

// terminalSize is the size of w's terminal, nil when w is no terminal.
func terminalSize(w io.Writer) func() (width, height int) {
	f, ok := w.(*os.File)
	if !ok || !term.IsTerminal(int(f.Fd())) {
		return nil
	}
	return func() (int, int) {
		width, height, err := term.GetSize(int(f.Fd()))
		if err != nil || width <= 0 || height <= 0 {
			return 80, 24
		}
		return width, height
	}
}

// logsAboveTable decorates the logger's writer with the live table, if there is one, so a log
// line erases the table, prints and redraws it.
func logsAboveTable(monitor *progressTableMonitor) []fx.Option {
	if monitor == nil {
		return nil
	}
	live, ok := monitor.renderer.(*liveTableRenderer)
	if !ok {
		return nil
	}
	return []fx.Option{fx.Decorate(func(zapcore.WriteSyncer) zapcore.WriteSyncer { return zapcore.AddSync(live) })}
}
