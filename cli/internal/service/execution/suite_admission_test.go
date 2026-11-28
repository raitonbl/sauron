package execution

import (
	"cmp"
	"context"
	"fmt"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"
	"testing/synctest"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"

	"github.com/delfimarime/sauron/cli/internal/service"
)

const ungrouped = "ungrouped"

// admissionFiles is a feature file per suite named, each holding one scenario named after
// its suite: "ungrouped" in no group, any other name in the group of that name.
func admissionFiles(suites ...string) map[string]string {
	files := make(map[string]string, len(suites))
	for _, name := range suites {
		feature := fmt.Sprintf("Feature: x\n  Scenario: %s\n    Given a\n", name)
		if name != ungrouped {
			feature = service.GroupTagPrefix + name + "\n" + feature
		}
		files["smoke/"+name+".feature"] = feature
	}
	return files
}

// suiteNameOf is the group a suite runs, or "ungrouped".
func suiteNameOf(s suite) string {
	if group, ok := strings.CutPrefix(s.Tags, service.GroupTagPrefix); ok {
		return group
	}
	return ungrouped
}

func namedSuite(name string) any {
	return mock.MatchedBy(func(s suite) bool { return suiteNameOf(s) == name })
}

// waitingOf describes events' ScenarioWaiting, each as its scenario's name and when it came
// after start, sorted.
func waitingOf(events []service.Event, start time.Time) []string {
	var got []string
	for _, e := range events {
		if waiting, ok := e.(service.ScenarioWaiting); ok {
			got = append(got, fmt.Sprintf("%s at %s", waiting.Scenario.Name, waiting.At.Sub(start)))
		}
	}
	slices.Sort(got)
	return got
}

func TestSuiteAdmissionConcurrency(t *testing.T) {
	tests := []struct {
		name   string
		limit  int
		suites []string
		want   map[string]int
		// wantWaiting is each scenario of a suite that queued, the groups being admitted first.
		wantWaiting []string
	}{
		{
			name:   "no group: the ungrouped suite at the limit",
			limit:  4,
			suites: []string{ungrouped},
			want:   map[string]int{ungrouped: 4},
		},
		{
			name:   "the ungrouped suite leaves a permit to each group",
			limit:  4,
			suites: []string{ungrouped, "a", "b"},
			want:   map[string]int{ungrouped: 2, "a": 1, "b": 1},
		},
		{
			name:        "as many groups as permits: the ungrouped suite keeps one",
			limit:       3,
			suites:      []string{ungrouped, "a", "b", "c"},
			want:        map[string]int{ungrouped: 1, "a": 1, "b": 1, "c": 1},
			wantWaiting: []string{"ungrouped at 0s"},
		},
		{
			name:        "more groups than permits: the ungrouped suite keeps one",
			limit:       1,
			suites:      []string{ungrouped, "a", "b"},
			want:        map[string]int{ungrouped: 1, "a": 1, "b": 1},
			wantWaiting: []string{"b at 0s", "ungrouped at 0s"},
		},
		{
			name:        "no ungrouped scenario: only the groups, at 1 each",
			limit:       2,
			suites:      []string{"a", "b", "c"},
			want:        map[string]int{"a": 1, "b": 1, "c": 1},
			wantWaiting: []string{"c at 0s"},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				// Arrange
				dir := writeFiles(t, admissionFiles(tt.suites...))
				monitor, events := recordEvents()
				start := time.Now()
				var (
					mu  sync.Mutex
					got = map[string]int{}
				)
				exec := &MockBasedSuiteRunner{}
				exec.On("Run", mock.Anything, mock.Anything).Run(func(args mock.Arguments) {
					s := args.Get(1).(suite)
					mu.Lock()
					got[suiteNameOf(s)] = s.Concurrency
					mu.Unlock()
					time.Sleep(time.Second)
				}).Return(nil).Times(len(tt.suites))

				// Act
				_, err := newService(exec, tt.limit).Run(t.Context(), service.ExecutionPlan{Path: filepath.Join(dir, "smoke"), Monitor: monitor})

				// Assert
				require.NoError(t, err)
				exec.AssertExpectations(t)
				assert.Equal(t, tt.want, got)
				assert.Equal(t, tt.wantWaiting, waitingOf(events(), start))
			})
		})
	}
}

// suiteClock records when each suite's runner was called after start, and by how much the
// running suites' concurrency ever went over limit.
type suiteClock struct {
	mu       sync.Mutex
	start    time.Time
	limit    int
	calledAt map[string]time.Duration
	running  int
	overran  int
}

func newSuiteClock(limit int) *suiteClock {
	return &suiteClock{start: time.Now(), limit: limit, calledAt: map[string]time.Duration{}}
}

// run is the runner of the suite named name: it takes sleep, then panics with panicWith
// unless it is nil.
func (c *suiteClock) run(name string, sleep time.Duration, panicWith error) func(mock.Arguments) {
	return func(args mock.Arguments) {
		s := args.Get(1).(suite)
		c.mu.Lock()
		c.calledAt[name] = time.Since(c.start)
		c.running += s.Concurrency
		c.overran = max(c.overran, c.running-c.limit)
		c.mu.Unlock()
		time.Sleep(sleep)
		c.mu.Lock()
		c.running -= s.Concurrency
		c.mu.Unlock()
		if panicWith != nil {
			panic(panicWith)
		}
	}
}

// TestSuiteAdmissionQueue runs, in a bubble, suites whose runner takes 10s unless sleep says
// otherwise, and records when each was called.
func TestSuiteAdmissionQueue(t *testing.T) {
	tests := []struct {
		name   string
		limit  int
		suites []string
		sleep  map[string]time.Duration
		// returns and panics are what a suite's runner returns, or panics with, once it slept.
		returns map[string]error
		panics  map[string]error
		// wantCalledAt is when each suite's runner was called, after the run started.
		wantCalledAt map[string]time.Duration
		wantWaiting  []string
		wantErr      error
		wantMsg      string
	}{
		{
			name:         "groups first: the last group and the ungrouped suite wait for the first groups' permits",
			limit:        2,
			suites:       []string{ungrouped, "a", "b", "c"},
			sleep:        map[string]time.Duration{ungrouped: 30 * time.Second},
			wantCalledAt: map[string]time.Duration{"a": 0, "b": 0, "c": 10 * time.Second, ungrouped: 10 * time.Second},
			wantWaiting:  []string{"c at 0s", "ungrouped at 0s"},
		},
		{
			name:         "at a limit of 1 the groups run one after another, by name",
			limit:        1,
			suites:       []string{"a", "b", "c"},
			wantCalledAt: map[string]time.Duration{"a": 0, "b": 10 * time.Second, "c": 20 * time.Second},
			wantWaiting:  []string{"b at 0s", "c at 0s"},
		},
		{
			name:         "at a limit of 1 the ungrouped suite runs after the group",
			limit:        1,
			suites:       []string{ungrouped, "a"},
			wantCalledAt: map[string]time.Duration{"a": 0, ungrouped: 10 * time.Second},
			wantWaiting:  []string{"ungrouped at 0s"},
		},
		{
			name:         "no suite waits when every suite has its permits",
			limit:        3,
			suites:       []string{ungrouped, "a", "b"},
			wantCalledAt: map[string]time.Duration{ungrouped: 0, "a": 0, "b": 0},
		},
		{
			name:         "a suite that fails gives its permit back, and the suites behind it still run",
			limit:        1,
			suites:       []string{"a", "b", "c"},
			returns:      map[string]error{"a": errBoom},
			wantCalledAt: map[string]time.Duration{"a": 0, "b": 10 * time.Second, "c": 20 * time.Second},
			wantWaiting:  []string{"b at 0s", "c at 0s"},
			wantErr:      errBoom,
			wantMsg:      "execution: boom",
		},
		{
			name:         "a suite whose runner panics gives its permit back, and the suites behind it still run",
			limit:        1,
			suites:       []string{"a", "b", "c"},
			panics:       map[string]error{"a": errBoom},
			wantCalledAt: map[string]time.Duration{"a": 0, "b": 10 * time.Second, "c": 20 * time.Second},
			wantWaiting:  []string{"b at 0s", "c at 0s"},
			wantErr:      errBoom,
			wantMsg:      "execution: task panicked: boom",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				// Arrange
				dir := writeFiles(t, admissionFiles(tt.suites...))
				monitor, events := recordEvents()
				clock := newSuiteClock(tt.limit)
				exec := &MockBasedSuiteRunner{}
				for _, name := range tt.suites {
					sleep := cmp.Or(tt.sleep[name], 10*time.Second)
					exec.On("Run", mock.Anything, namedSuite(name)).Run(clock.run(name, sleep, tt.panics[name])).Return(tt.returns[name]).Once()
				}

				// Act
				_, err := newService(exec, tt.limit).Run(t.Context(), service.ExecutionPlan{Path: filepath.Join(dir, "smoke"), Monitor: monitor})

				// Assert
				exec.AssertExpectations(t)
				assert.Equal(t, tt.wantCalledAt, clock.calledAt)
				assert.Zero(t, clock.overran, "the running suites' concurrency never adds up to more than the limit")
				assert.Equal(t, tt.wantWaiting, waitingOf(events(), clock.start), "one ScenarioWaiting per scenario of a suite that queued")
				if tt.wantErr == nil {
					require.NoError(t, err)
					return
				}
				require.ErrorIs(t, err, tt.wantErr)
				assert.True(t, strings.HasPrefix(err.Error(), tt.wantMsg), "%q starts with %q", err.Error(), tt.wantMsg)
			})
		})
	}
}

// assertEventsByScenario checks the scenario events of each scenario of want, by
// "file:scenario".
func assertEventsByScenario(t *testing.T, want map[string][]string, events []service.Event) {
	t.Helper()
	for key, wantEvents := range want {
		file, name, _ := strings.Cut(key, ":")
		assert.Equal(t, wantEvents, eventsOfScenario(events, file, name), key)
	}
}

// eventsOfScenario is scenarioEventsOf, of the scenario named name only.
func eventsOfScenario(events []service.Event, file, name string) []string {
	var got []string
	for _, e := range scenarioEventsOf(events, file) {
		if strings.Fields(e)[1] == name {
			got = append(got, e)
		}
	}
	return got
}

// endOnceAnnounced is the runner of the admitted suite: once a suite queued behind it was
// announced (or a minute passed without one), it calls end, then finishes its scenarios.
func endOnceAnnounced(announced <-chan struct{}, end func()) func(mock.Arguments) {
	return func(args mock.Arguments) {
		select {
		case <-announced:
		case <-time.After(time.Minute):
		}
		end()
		finishEach(service.OutcomePassed)(args)
	}
}

// splitByFeature splits results into those of the feature file named name and the others.
func splitByFeature(results []service.ScenarioResult, name string) (named, others []service.ScenarioResult) {
	for _, result := range results {
		if featureName(result.Scenario.Source.Path) == name {
			named = append(named, result)
			continue
		}
		others = append(others, result)
	}
	return named, others
}

// skippedAs is the result of a scenario skipped before it started: its reason, and an error
// that is each of errs and reads msg.
type skippedAs struct {
	outcome service.Outcome
	reason  service.OutcomeReason
	errs    []error
	msg     string
}

func (want skippedAs) assert(t *testing.T, results []service.ScenarioResult) {
	t.Helper()
	for _, result := range results {
		name := result.Scenario.Name
		assert.Equal(t, want.outcome, result.Outcome, name)
		assert.Equal(t, want.reason, result.Reason, name)
		assert.Zero(t, result.Duration, name)
		assert.Zero(t, result.Step, name)
		for _, err := range want.errs {
			assert.ErrorIs(t, result.Err, err, name)
		}
		assert.EqualError(t, result.Err, want.msg, name)
	}
}

// TestSuiteAdmissionEndsBeforeASuiteIsAdmitted runs, in a bubble, the group "g", which ends the
// run's admission once a suite queued behind it was announced; the suites never admitted are
// skipped by the run, without the suite runner.
func TestSuiteAdmissionEndsBeforeASuiteIsAdmitted(t *testing.T) {
	const twoScenarios = "@sauron_group_h\nFeature: x\n  Scenario: y\n    Given a\n  Scenario: empty\n"
	type ends struct {
		drain, cancel context.CancelFunc
	}
	var (
		drainIt         = func(e ends) { e.drain(); time.Sleep(time.Second) }
		cancelIt        = func(e ends) { e.cancel() }
		drainThenCancel = func(e ends) { drainIt(e); e.cancel(); time.Sleep(time.Second) }
		drained         = skippedAs{outcome: service.OutcomeSkipped, reason: service.OutcomeReasonDrained, errs: []error{errDrained}, msg: "executor: run drained"}
		cancelled       = skippedAs{
			outcome: service.OutcomeCancelled, errs: []error{errSkipped, context.Canceled}, msg: "executor: run cancelled: context canceled",
		}
	)
	tests := []struct {
		name  string
		limit int
		files map[string]string
		// admitted is the one suite the runner is called for; it calls end once a suite was
		// announced, then finishes its scenarios. With none admitted, end runs before the run.
		admitted string
		end      func(ends)
		// wantEvents are the events of each scenario never admitted, by "file:scenario".
		wantEvents   map[string][]string
		wantSkipped  skippedAs
		wantDraining int
	}{
		{
			name:     "drained while queued: skipped as drained, while the running suite finishes",
			limit:    1,
			files:    admissionFiles("g", "h"),
			admitted: "g",
			end:      drainIt,
			wantEvents: map[string][]string{
				"h.feature:h": {"waiting h", "finished h SKIPPED DRAINED"},
			},
			wantSkipped:  drained,
			wantDraining: 1,
		},
		{
			name:     "cancelled while queued: skipped as cancelled",
			limit:    1,
			files:    admissionFiles("g", "h"),
			admitted: "g",
			end:      cancelIt,
			wantEvents: map[string][]string{
				"h.feature:h": {"waiting h", "finished h CANCELLED"},
			},
			wantSkipped: cancelled,
		},
		{
			name:     "drained, then cancelled: stays drained, finished once",
			limit:    1,
			files:    admissionFiles("g", "h"),
			admitted: "g",
			end:      drainThenCancel,
			wantEvents: map[string][]string{
				"h.feature:h": {"waiting h", "finished h SKIPPED DRAINED"},
			},
			wantSkipped:  drained,
			wantDraining: 1,
		},
		{
			name:     "two suites queued: each scenario announced and finished once",
			limit:    1,
			files:    admissionFiles("g", "h", "i"),
			admitted: "g",
			end:      drainIt,
			wantEvents: map[string][]string{
				"h.feature:h": {"waiting h", "finished h SKIPPED DRAINED"},
				"i.feature:i": {"waiting i", "finished i SKIPPED DRAINED"},
			},
			wantSkipped:  drained,
			wantDraining: 1,
		},
		{
			name:     "a stepless scenario of a queued suite is skipped like the others",
			limit:    1,
			files:    map[string]string{"smoke/g.feature": admissionFiles("g")["smoke/g.feature"], "smoke/h.feature": twoScenarios},
			admitted: "g",
			end:      drainIt,
			wantEvents: map[string][]string{
				"h.feature:y":     {"waiting y", "finished y SKIPPED DRAINED"},
				"h.feature:empty": {"waiting empty", "finished empty SKIPPED DRAINED"},
			},
			wantSkipped:  drained,
			wantDraining: 1,
		},
		{
			name:  "cancelled before the run starts: no suite admitted and none announced, though every permit is free",
			limit: 2,
			files: admissionFiles("g", "h"),
			end:   cancelIt,
			wantEvents: map[string][]string{
				"g.feature:g": {"finished g CANCELLED"},
				"h.feature:h": {"finished h CANCELLED"},
			},
			wantSkipped: cancelled,
		},
		{
			name:  "drained before the run starts: no suite admitted and none announced, though every permit is free",
			limit: 2,
			files: admissionFiles("g", "h"),
			end:   drainIt,
			wantEvents: map[string][]string{
				"g.feature:g": {"finished g SKIPPED DRAINED"},
				"h.feature:h": {"finished h SKIPPED DRAINED"},
			},
			wantSkipped:  drained,
			wantDraining: 1,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				// Arrange
				dir := writeFiles(t, tt.files)
				ctx, cancel := context.WithCancel(t.Context())
				defer cancel()
				drain := make(chan struct{})
				end := func() { tt.end(ends{drain: func() { close(drain) }, cancel: cancel}) }
				recorder, events := recordEvents()
				monitor, waited := signalFirstWait(recorder)
				exec := &MockBasedSuiteRunner{}
				if tt.admitted == "" {
					end()
				} else {
					exec.On("Run", mock.Anything, namedSuite(tt.admitted)).Run(endOnceAnnounced(waited, end)).Return(nil).Once()
				}

				// Act
				got, err := newService(exec, tt.limit).Run(ctx, service.ExecutionPlan{Path: filepath.Join(dir, "smoke"), Monitor: monitor, Drain: drain})

				// Assert
				require.NoError(t, err)
				exec.AssertExpectations(t)
				seen := events()
				assert.Equal(t, tt.wantDraining, countDraining(seen), "RunDraining")
				assertEventsByScenario(t, tt.wantEvents, seen)
				admitted, neverAdmitted := splitByFeature(got.Results, tt.admitted)
				for _, result := range admitted {
					assert.Equal(t, service.OutcomePassed, result.Outcome, "the admitted suite finishes")
				}
				assert.Len(t, neverAdmitted, len(tt.wantEvents), "every scenario never admitted has a result")
				tt.wantSkipped.assert(t, neverAdmitted)
			})
		})
	}
}
