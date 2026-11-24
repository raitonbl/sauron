package cmd

import (
	"fmt"
	"slices"
	"strconv"
	"strings"
	"time"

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
	// stepStatus is how the step a finished scenario stopped at ended.
	stepStatus service.StepStatus
	err        error
	// since is when the scenario began to wait or to run.
	since    time.Time
	started  bool
	duration time.Duration
}

func newProgressRow(p service.PlannedScenario) *progressRow {
	return &progressRow{scenario: p.Scenario, group: p.Group, keywords: p.Keywords, status: statusPending, steps: p.Steps}
}

func (r *progressRow) finished() bool { return r.outcome != 0 }

func (r *progressRow) finish(res service.ScenarioResult) {
	r.status = statusOf(res)
	r.outcome = res.Outcome
	r.step = res.Step
	r.stepStatus = res.StepStatus
	r.duration = res.Duration
	r.err = res.Err
	r.started = r.started || res.Step > 0 || res.Duration > 0
}

func statusOf(res service.ScenarioResult) string {
	switch {
	case res.Outcome == service.OutcomePassed:
		return statusPassed
	case res.Outcome == service.OutcomeSkipped:
		return statusSkipped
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

// rowKey is a scenario's feature file and line: the pickle ids of the plan and of the suite's
// own parse differ.
type rowKey struct {
	path string
	line int64
}

func keyOf(s service.Scenario) rowKey { return rowKey{path: s.Source.Path, line: s.Line()} }

// progressTable is the state of a run's scenarios, one row each in the order written, folded
// from the run's events.
type progressTable struct {
	rows     []*progressRow
	byKey    map[rowKey]*progressRow
	start    time.Time
	last     time.Time
	draining bool
}

func newProgressTable() *progressTable {
	return &progressTable{byKey: map[rowKey]*progressRow{}}
}

// tableOfResult is the table of a run's result: its finished scenarios in the order planned,
// with no clock.
func tableOfResult(result *service.ExecutionResult) *progressTable {
	t := newProgressTable()
	for _, p := range result.Planned {
		t.add(p)
	}
	for _, f := range result.Features {
		for _, res := range f.Scenarios {
			if r := t.byKey[keyOf(res.Scenario)]; r != nil {
				r.finish(res)
			}
		}
	}
	t.rows = slices.DeleteFunc(t.rows, func(r *progressRow) bool { return !r.finished() })
	return t
}

func (t *progressTable) add(p service.PlannedScenario) {
	r := newProgressRow(p)
	t.rows = append(t.rows, r)
	t.byKey[keyOf(p.Scenario)] = r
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
		if r := t.byKey[keyOf(e.Scenario)]; r != nil {
			r.status, r.since = statusWaiting, e.At
		}
	case service.ScenarioStarted:
		t.last = e.At
		if r := t.byKey[keyOf(e.Scenario)]; r != nil {
			r.status, r.since, r.started, r.step = statusRunning, e.At, true, min(1, r.steps)
		}
	case service.StepStarted:
		t.last = e.At
		if r := t.byKey[keyOf(e.Scenario)]; r != nil && !r.stopped {
			r.step = e.Index + 1
		}
	case service.StepFinished:
		t.last = e.At
		if r := t.byKey[keyOf(e.Scenario)]; r != nil && e.Status != service.StepStatusPassed {
			r.stopped = true
		}
	case service.ScenarioFinished:
		t.last = e.At
		if r := t.byKey[keyOf(e.Result.Scenario)]; r != nil {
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
	for _, o := range []service.Outcome{service.OutcomePassed, service.OutcomeFailed, service.OutcomeErrored, service.OutcomeSkipped} {
		n := 0
		for _, r := range t.rows {
			if r.outcome == o {
				n++
			}
		}
		if n > 0 {
			outcomes = append(outcomes, strconv.Itoa(n)+" "+o.String())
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
