package scheduler

import (
	"context"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strconv"
	"sync"
	"sync/atomic"
	"testing"
	"testing/synctest"
	"time"

	"github.com/alitto/pond/v2"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/raitonbl/sauron/cli/internal/service"
	"github.com/raitonbl/sauron/cli/pkg/event"
	"github.com/raitonbl/sauron/cli/pkg/fs"
)

type runCall struct {
	ctx  context.Context
	plan service.RunPlan
}

func TestSchedulerSchedule(t *testing.T) {
	t.Run("a run outlives the request", func(t *testing.T) {
		// Arrange
		var calls atomic.Int32
		received := make(chan runCall, 1)
		block := blockingRunner(&calls)
		s, _ := newTestScheduler(t, newMockBasedRunner(func(ctx context.Context, plan service.RunPlan) error {
			received <- runCall{ctx: ctx, plan: plan}
			return block.Run(ctx, plan)
		}))
		given := spec(t, "Release check")
		given.Parameters = map[string]string{"version": "1"}
		given.MaximumConcurrency = 3
		given.Tags, given.Description = []string{"release"}, "Before the tag"
		requestCtx, endRequest := context.WithCancel(t.Context())

		// Act
		got, err := s.Schedule(requestCtx, given)
		endRequest()

		// Assert
		require.NoError(t, err)
		assert.Len(t, got.ID, 26)
		assert.Equal(t, service.ExecutionStateStarting, got.State)
		assert.False(t, got.CreationDate.IsZero())
		assert.Equal(t, time.UTC, got.CreationDate.Location())
		assert.Equal(t, given.Name, got.Name)
		assert.Equal(t, given.Path, got.Path)
		assert.Equal(t, given.ReportDirectory, got.ReportDirectory)
		assert.Equal(t, map[string]string{"version": "1"}, got.Parameters)
		assert.Equal(t, 3, got.MaximumConcurrency)
		assert.Equal(t, []string{"release"}, got.Tags)
		assert.Equal(t, "Before the tag", got.Description)
		assert.NotEmpty(t, got.EventID)
		assert.Equal(t, s.apiEvents.LastID(), got.EventID)

		got.Parameters["version"] = "2"
		kept, err := s.Get(got.ID)
		require.NoError(t, err)
		assert.Equal(t, map[string]string{"version": "1"}, kept.Parameters)

		call := <-received
		assert.Equal(t, got.ID, call.plan.ID)
		assert.Equal(t, given.Name, call.plan.Name)
		assert.Equal(t, given.Path, call.plan.Path)
		assert.Equal(t, given.ReportDirectory, call.plan.ReportDirectory)
		assert.NotNil(t, call.plan.Events)
		assert.NotNil(t, call.plan.Drain)
		require.Error(t, requestCtx.Err())
		assert.NoError(t, call.ctx.Err())
	})

	t.Run("without a report directory it makes a temporary one", func(t *testing.T) {
		// Arrange
		var calls atomic.Int32
		s, _ := newTestScheduler(t, blockingRunner(&calls))
		given := spec(t, "Release check")
		given.ReportDirectory = ""

		// Act
		got, err := s.Schedule(t.Context(), given)

		// Assert
		require.NoError(t, err)
		t.Cleanup(func() { _ = os.RemoveAll(got.ReportDirectory) })
		assert.DirExists(t, got.ReportDirectory)
		assert.Equal(t, filepath.Clean(os.TempDir()), filepath.Dir(got.ReportDirectory))
		assert.Regexp(t, `^sauron-report-\d+$`, filepath.Base(got.ReportDirectory))
	})

	t.Run("the plan carries the spec's parameters and concurrency", func(t *testing.T) {
		// Arrange
		var calls atomic.Int32
		received := make(chan service.RunPlan, 1)
		block := blockingRunner(&calls)
		s, _ := newTestScheduler(t, newMockBasedRunner(func(ctx context.Context, plan service.RunPlan) error {
			received <- plan
			return block.Run(ctx, plan)
		}))
		given := spec(t, "Release check")
		given.Parameters = map[string]string{"version": "1"}
		given.MaximumConcurrency = 3

		// Act
		_, err := s.Schedule(t.Context(), given)
		given.Parameters["version"] = "2"
		got := <-received

		// Assert
		require.NoError(t, err)
		assert.Equal(t, map[string]string{"version": "1"}, got.Parameters)
		assert.Equal(t, 3, got.MaximumConcurrency)
	})

	refusals := []struct {
		name    string
		setup   func(*scheduler)
		wantErr string
	}{
		{name: "a refused submit ends the execution errored",
			setup:   func(s *scheduler) { s.submitToAppPondPool = refusingAfter(0, s.submitToAppPondPool) },
			wantErr: "scheduler: start: pool stopped"},
		{name: "a refused subscriber ends the execution errored",
			setup:   func(s *scheduler) { s.submitToAppPondPool = refusingAfter(1, s.submitToAppPondPool) },
			wantErr: "scheduler: start: pool stopped"},
	}
	for _, tt := range refusals {
		t.Run(tt.name, func(t *testing.T) {
			// Arrange
			var calls atomic.Int32
			s, rec := newTestScheduler(t, blockingRunner(&calls))
			tt.setup(s)

			// Act
			got, err := s.Schedule(t.Context(), spec(t, "Release check"))

			// Assert
			require.NoError(t, err)
			assert.Equal(t, service.ExecutionStateStarting, got.State)
			final, waitErr := s.Wait(t.Context(), got.ID)
			assert.Equal(t, service.ExecutionStateErrored, final.State)
			require.ErrorIs(t, waitErr, pond.ErrPoolStopped)
			require.EqualError(t, waitErr, tt.wantErr)
			snapshot, getErr := s.Get(got.ID)
			require.NoError(t, getErr)
			assert.Equal(t, service.ExecutionStateErrored, snapshot.State)
			assert.Equal(t, tt.wantErr, snapshot.Error)
			assert.Equal(t, []service.ExecutionState{service.ExecutionStateStarting, service.ExecutionStateErrored}, rec.states(got.ID))
			assert.Zero(t, calls.Load())
		})
	}
}

// On a pool of one worker per CPU the last two runs would still be queued.
func TestSchedulerRunsEveryExecutionAtOnce(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		// Arrange
		var calls atomic.Int32
		s, _ := newTestScheduler(t, blockingRunner(&calls))
		n := runtime.GOMAXPROCS(0) + 2
		ids := make([]string, 0, n)
		for i := range n {
			ids = append(ids, schedule(t, s, "run "+strconv.Itoa(i)).ID)
		}

		// Act
		synctest.Wait()
		started := int(calls.Load())
		err := s.Stop(t.Context())

		// Assert
		assert.Equal(t, n, started)
		require.NoError(t, err)
		for _, id := range ids {
			assert.Equal(t, service.ExecutionStateStopped, stateOf(t, s, id))
		}
	})
}

const reportDir = "report"

func running(name string) func(*testing.T, *scheduler, string) {
	return func(t *testing.T, s *scheduler, _ string) {
		t.Helper()
		schedule(t, s, name)
	}
}

func finished(name string) func(*testing.T, *scheduler, string) {
	return func(t *testing.T, s *scheduler, _ string) {
		t.Helper()
		got := schedule(t, s, name)
		_, err := s.Cancel(got.ID)
		require.NoError(t, err)
		_, _ = s.Wait(t.Context(), got.ID)
	}
}

func writeFileIn(directory string) func(*testing.T, *scheduler, string) {
	return func(t *testing.T, _ *scheduler, root string) {
		t.Helper()
		require.NoError(t, os.MkdirAll(filepath.Join(root, directory), 0o755))
		require.NoError(t, os.WriteFile(filepath.Join(root, directory, "report.html"), []byte("old"), 0o600))
	}
}

func fileAt(directory string) func(*testing.T, *scheduler, string) {
	return func(t *testing.T, _ *scheduler, root string) {
		t.Helper()
		require.NoError(t, os.WriteFile(filepath.Join(root, directory), []byte("old"), 0o600))
	}
}

func nothing(*testing.T, *scheduler, string) {}

func requireErrorsAre(t *testing.T, want, got []error) {
	t.Helper()
	require.Len(t, got, len(want))
	for i := range want {
		require.ErrorIs(t, got[i], want[i])
	}
}

func TestSchedulerConflicts(t *testing.T) {
	const name = "Release check"
	// Conflicts lists the name's clash; Schedule also refuses a given report directory that is not empty.
	tests := []struct {
		name         string
		existing     func(t *testing.T, s *scheduler, root string)
		specName     string
		want         []error
		wantSchedule []error
	}{
		{name: "none", existing: nothing, specName: name},
		{name: "name of a running execution", existing: running(name), specName: name,
			want: []error{service.ErrNameTaken}, wantSchedule: []error{service.ErrNameTaken}},
		{name: "name of a finished execution", existing: finished(name), specName: name,
			want: []error{service.ErrNameTaken}, wantSchedule: []error{service.ErrNameTaken}},
		{name: "report directory holding a file", existing: writeFileIn(reportDir), specName: name,
			wantSchedule: []error{fs.ErrDirNotEmpty}},
		{name: "report directory is a file", existing: fileAt(reportDir), specName: name,
			wantSchedule: []error{fs.ErrNotDir}},
		{name: "an empty name never clashes", existing: running(""), specName: ""},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Arrange
			var calls atomic.Int32
			s, _ := newTestScheduler(t, blockingRunner(&calls))
			root := t.TempDir()
			tt.existing(t, s, root)
			given := spec(t, tt.specName)
			given.ReportDirectory = filepath.Join(root, reportDir)

			// Act
			got, err := s.Conflicts(given.Name)
			_, scheduleErr := s.Schedule(t.Context(), given)

			// Assert
			require.NoError(t, err)
			requireErrorsAre(t, tt.want, got)
			if len(tt.wantSchedule) == 0 {
				require.NoError(t, scheduleErr)
				return
			}
			var conflict *service.ConflictError
			require.ErrorAs(t, scheduleErr, &conflict)
			requireErrorsAre(t, tt.wantSchedule, conflict.Conflicts)
		})
	}

	t.Run("reserves nothing", func(t *testing.T) {
		// Arrange
		var calls atomic.Int32
		s, _ := newTestScheduler(t, blockingRunner(&calls))
		given := spec(t, name)

		// Act
		first, firstErr := s.Conflicts(given.Name)
		second, secondErr := s.Conflicts(given.Name)
		_, err := s.Schedule(t.Context(), given)

		// Assert
		require.NoError(t, firstErr)
		require.NoError(t, secondErr)
		assert.Empty(t, first)
		assert.Empty(t, second)
		require.NoError(t, err)
		all, _ := s.List()
		assert.Len(t, all, 1)
	})

	t.Run("shutting down", func(t *testing.T) {
		// Arrange
		var calls atomic.Int32
		s, _ := newTestScheduler(t, blockingRunner(&calls))
		given := spec(t, name)
		require.NoError(t, s.Stop(t.Context()))

		// Act
		_, conflictsErr := s.Conflicts(given.Name)
		_, scheduleErr := s.Schedule(t.Context(), given)

		// Assert
		require.ErrorIs(t, conflictsErr, service.ErrShuttingDown)
		require.ErrorIs(t, scheduleErr, service.ErrShuttingDown)
		assert.Zero(t, calls.Load())
	})
}

func TestSchedulerScheduleIsAtomic(t *testing.T) {
	// Arrange
	const callers = 32
	var calls atomic.Int32
	s, _ := newTestScheduler(t, blockingRunner(&calls))
	given := spec(t, "Release check")
	errs := make([]error, callers)
	release := make(chan struct{})
	var wg sync.WaitGroup

	// Act
	for i := range callers {
		wg.Go(func() {
			<-release
			_, errs[i] = s.Schedule(t.Context(), given)
		})
	}
	close(release)
	wg.Wait()

	// Assert
	var won, lost int
	for _, err := range errs {
		if err == nil {
			won++
			continue
		}
		var conflict *service.ConflictError
		require.ErrorAs(t, err, &conflict)
		require.ErrorIs(t, err, service.ErrNameTaken)
		lost++
	}
	assert.Equal(t, 1, won)
	assert.Equal(t, callers-1, lost)
	assert.Eventually(t, func() bool { return calls.Load() == 1 }, time.Second, time.Millisecond)
	assert.Never(t, func() bool { return calls.Load() > 1 }, 20*time.Millisecond, time.Millisecond)
}

func TestSchedulerLifecycle(t *testing.T) {
	started, sc := runEvents()
	a, b := sc[0], sc[1]
	finishedA := scenarioFinished(a, service.OutcomePassed, nil, 2)
	failedA := scenarioFinished(a, service.OutcomeFailed, errBoom, 2)
	finishedB := scenarioFinished(b, service.OutcomePassed, nil, 3)
	runFinished := service.RunFinishedEvent{At: atSecond(4)}
	tests := []struct {
		name    string
		runner  service.Runner
		want    []service.ExecutionState
		wantErr string
	}{
		{name: "refused before it started", runner: refusingRunner(errBoom),
			want: []service.ExecutionState{service.ExecutionStateStarting, service.ExecutionStateErrored}, wantErr: "boom"},
		{name: "runs and passes", runner: replayingRunner(nil, started, finishedA, finishedB, runFinished),
			want: []service.ExecutionState{service.ExecutionStateStarting, service.ExecutionStateRunning, service.ExecutionStateComplete}},
		{name: "runs and fails", runner: replayingRunner(nil, started, failedA, finishedB, runFinished),
			want: []service.ExecutionState{service.ExecutionStateStarting, service.ExecutionStateRunning, service.ExecutionStateFailed}},
		{name: "run error", runner: replayingRunner(errBoom, started, runFinished),
			want: []service.ExecutionState{service.ExecutionStateStarting, service.ExecutionStateRunning, service.ExecutionStateErrored}, wantErr: "boom"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Arrange
			s, rec := newTestScheduler(t, tt.runner)

			// Act
			scheduled, err := s.Schedule(t.Context(), spec(t, "Release check"))
			require.NoError(t, err)
			_, _ = s.Wait(t.Context(), scheduled.ID)

			// Assert
			assert.Equal(t, tt.want, rec.states(scheduled.ID))
			got, err := s.Get(scheduled.ID)
			require.NoError(t, err)
			assert.Equal(t, tt.wantErr, got.Error)
			assert.Equal(t, tt.want[len(tt.want)-1], got.State)
		})
	}

	t.Run("an observer sees every event before the final state", func(t *testing.T) {
		// Arrange
		events := []service.Event{started, finishedA, finishedB, runFinished}
		s, _ := newTestScheduler(t, replayingRunner(nil, events...))
		var seen []service.Event
		given := spec(t, "Release check")
		given.Observers = []service.Observer{func(envelopes <-chan event.Envelope[service.Event]) {
			for env := range envelopes {
				seen = append(seen, env.Event)
			}
		}}

		// Act
		scheduled, err := s.Schedule(t.Context(), given)
		require.NoError(t, err)
		_, waitErr := s.Wait(t.Context(), scheduled.ID)

		// Assert
		require.NoError(t, waitErr)
		assert.Equal(t, events, seen)
	})
}

const unknownExecutionID = "01JDZ8ZZZZZZZZZZZZZZZZZZZZ"

func TestSchedulerCancel(t *testing.T) {
	started, _ := runEvents()
	tests := []struct {
		name    string
		events  []service.Event
		arrange func(t *testing.T, s *scheduler, run *heldRun) string
		wantErr error
	}{
		{name: "unknown id",
			arrange: func(*testing.T, *scheduler, *heldRun) string { return unknownExecutionID },
			wantErr: service.ErrExecutionNotFound},
		{name: "running", events: []service.Event{started},
			arrange: func(t *testing.T, s *scheduler, _ *heldRun) string {
				t.Helper()
				id := schedule(t, s, "Release check").ID
				requireState(t, s, id, service.ExecutionStateRunning)
				return id
			}},
		{name: "starting",
			arrange: func(t *testing.T, s *scheduler, _ *heldRun) string {
				t.Helper()
				return schedule(t, s, "Release check").ID
			}},
		{name: "finished",
			arrange: func(t *testing.T, s *scheduler, run *heldRun) string {
				t.Helper()
				id := schedule(t, s, "Release check").ID
				_, err := s.Cancel(id)
				require.NoError(t, err)
				run.release()
				_, _ = s.Wait(t.Context(), id)
				return id
			},
			wantErr: service.ErrExecutionAlreadyFinished},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Arrange
			run := newHeldRun(t, tt.events...)
			s, rec := newTestScheduler(t, run.runner)
			id := tt.arrange(t, s, run)

			// Act
			got, err := s.Cancel(id)
			again, againErr := s.Cancel(id)

			// Assert
			if tt.wantErr != nil {
				require.ErrorIs(t, err, tt.wantErr)
				require.ErrorIs(t, againErr, tt.wantErr)
				return
			}
			require.NoError(t, err)
			require.NoError(t, againErr)
			assert.Equal(t, service.ExecutionStateCancelling, got.State)
			assert.Equal(t, got, again)
			<-run.cancelled
			run.release()
			_, waitErr := s.Wait(t.Context(), id)
			require.ErrorIs(t, waitErr, context.Canceled)
			final, err := s.Get(id)
			require.NoError(t, err)
			assert.Equal(t, service.ExecutionStateStopped, final.State)
			states := rec.states(id)
			assert.Equal(t, []service.ExecutionState{service.ExecutionStateCancelling, service.ExecutionStateStopped}, states[len(states)-2:])
			assert.Equal(t, 1, countOf(states, service.ExecutionStateCancelling))
		})
	}
}

func countOf(states []service.ExecutionState, want service.ExecutionState) int {
	var n int
	for _, state := range states {
		if state == want {
			n++
		}
	}
	return n
}

func TestSchedulerDrain(t *testing.T) {
	tests := []struct {
		name    string
		arrange func(t *testing.T, s *scheduler) string
		wantErr error
	}{
		{name: "unknown id",
			arrange: func(*testing.T, *scheduler) string { return unknownExecutionID },
			wantErr: service.ErrExecutionNotFound},
		{name: "known",
			arrange: func(t *testing.T, s *scheduler) string {
				t.Helper()
				return schedule(t, s, "Release check").ID
			}},
		{name: "twice",
			arrange: func(t *testing.T, s *scheduler) string {
				t.Helper()
				id := schedule(t, s, "Release check").ID
				require.NoError(t, s.Drain(id))
				return id
			}},
		{name: "finished",
			arrange: func(t *testing.T, s *scheduler) string {
				t.Helper()
				id := schedule(t, s, "Release check").ID
				require.NoError(t, s.Drain(id))
				_, _ = s.Wait(t.Context(), id)
				return id
			}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Arrange
			drains := make(chan (<-chan struct{}), 1)
			s, rec := newTestScheduler(t, drainingRunner(drains))
			id := tt.arrange(t, s)

			// Act
			err := s.Drain(id)

			// Assert
			if tt.wantErr != nil {
				require.ErrorIs(t, err, tt.wantErr)
				return
			}
			require.NoError(t, err)
			assert.True(t, closed(<-drains))
			_, waitErr := s.Wait(t.Context(), id)
			require.NoError(t, waitErr)
			assert.Zero(t, countOf(rec.states(id), service.ExecutionStateCancelling))
		})
	}
}

func TestSchedulerRemove(t *testing.T) {
	const name = "Release check"
	finishedIn := func(reportDirectory string) func(t *testing.T, s *scheduler, run *heldRun) service.ExecutionSnapshot {
		return func(t *testing.T, s *scheduler, run *heldRun) service.ExecutionSnapshot {
			t.Helper()
			given := spec(t, name)
			given.ReportDirectory = reportDirectory
			scheduled, err := s.Schedule(t.Context(), given)
			require.NoError(t, err)
			t.Cleanup(func() { _ = os.RemoveAll(scheduled.ReportDirectory) })
			require.NoError(t, os.MkdirAll(scheduled.ReportDirectory, 0o755))
			require.NoError(t, os.WriteFile(filepath.Join(scheduled.ReportDirectory, "overview.yaml"), []byte("x"), 0o600))
			_, err = s.Cancel(scheduled.ID)
			require.NoError(t, err)
			run.release()
			_, _ = s.Wait(t.Context(), scheduled.ID)
			return scheduled
		}
	}
	tests := []struct {
		name            string
		arrange         func(t *testing.T, s *scheduler, run *heldRun) service.ExecutionSnapshot
		wantErr         error
		wantListed      int
		assertDirectory func(t assert.TestingT, path string, msgAndArgs ...any) bool
	}{
		{name: "unknown id",
			arrange: func(*testing.T, *scheduler, *heldRun) service.ExecutionSnapshot {
				return service.ExecutionSnapshot{ID: unknownExecutionID}
			},
			wantErr: service.ErrExecutionNotFound},
		{name: "running",
			arrange: func(t *testing.T, s *scheduler, _ *heldRun) service.ExecutionSnapshot {
				t.Helper()
				return schedule(t, s, name)
			},
			wantErr: service.ErrExecutionNotFinished, wantListed: 1},
		{name: "finished, in a report directory it was given", arrange: finishedIn(filepath.Join(t.TempDir(), reportDir)),
			assertDirectory: assert.DirExists},
		{name: "finished, in the report directory it made", arrange: finishedIn(""),
			assertDirectory: assert.NoDirExists},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Arrange
			run := newHeldRun(t)
			s, rec := newTestScheduler(t, run.runner)
			given := tt.arrange(t, s, run)

			// Act
			err := s.Remove(given.ID)

			// Assert
			all, _ := s.List()
			assert.Len(t, all, tt.wantListed)
			if tt.wantErr != nil {
				require.ErrorIs(t, err, tt.wantErr)
				return
			}
			require.NoError(t, err)
			_, getErr := s.Get(given.ID)
			require.ErrorIs(t, getErr, service.ErrExecutionNotFound)
			assert.Equal(t,
				recordedChange{Kind: service.ExecutionDeleted, ID: given.ID, State: service.ExecutionStateStopped},
				rec.last())
			tt.assertDirectory(t, given.ReportDirectory)
			conflicts, conflictsErr := s.Conflicts(name)
			require.NoError(t, conflictsErr)
			assert.Empty(t, conflicts)
		})
	}
}

// The folder is deleted before the execution is forgotten, so a failed delete can be retried.
func TestSchedulerRemoveKeepsTheExecutionWhenItsFolderStays(t *testing.T) {
	// Arrange
	run := newHeldRun(t)
	s, _ := newTestScheduler(t, run.runner)
	given := spec(t, "Release check")
	given.ReportDirectory = ""
	scheduled, err := s.Schedule(t.Context(), given)
	require.NoError(t, err)
	t.Cleanup(func() { _ = os.RemoveAll(scheduled.ReportDirectory) })
	locked := filepath.Join(scheduled.ReportDirectory, "scenario")
	require.NoError(t, os.Mkdir(locked, 0o755))
	require.NoError(t, os.WriteFile(filepath.Join(locked, "bdd.txt"), []byte("x"), 0o600))
	require.NoError(t, os.Chmod(locked, 0o500))
	t.Cleanup(func() { _ = os.Chmod(locked, 0o755) })
	_, err = s.Cancel(scheduled.ID)
	require.NoError(t, err)
	run.release()
	_, _ = s.Wait(t.Context(), scheduled.ID)
	if os.Remove(filepath.Join(locked, "bdd.txt")) == nil {
		t.Skip("the folder's mode does not stop a delete here")
	}

	// Act
	err = s.Remove(scheduled.ID)
	require.NoError(t, os.Chmod(locked, 0o755))
	retryErr := s.Remove(scheduled.ID)

	// Assert
	require.Error(t, err)
	require.NoError(t, retryErr)
	assert.NoDirExists(t, scheduled.ReportDirectory)
	_, getErr := s.Get(scheduled.ID)
	require.ErrorIs(t, getErr, service.ErrExecutionNotFound)
}

func TestSchedulerList(t *testing.T) {
	tests := []struct {
		name  string
		names []string
	}{
		{name: "none"},
		{name: "three", names: []string{"c", "a", "b"}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Arrange
			var calls atomic.Int32
			s, _ := newTestScheduler(t, blockingRunner(&calls))
			want := make([]string, 0, len(tt.names))
			for _, name := range tt.names {
				want = append(want, schedule(t, s, name).ID)
			}
			slices.Sort(want)

			// Act
			all, eventID := s.List()

			// Assert
			require.NotNil(t, all)
			got := make([]string, 0, len(all))
			for _, snapshot := range all {
				got = append(got, snapshot.ID)
			}
			assert.Equal(t, want, got)
			assert.Equal(t, s.apiEvents.LastID(), eventID)
			assert.Equal(t, len(tt.names) == 0, eventID == "")
		})
	}
}

func TestSchedulerView(t *testing.T) {
	started, sc := runEvents()
	tests := []struct {
		name      string
		arrange   func(t *testing.T, s *scheduler) string
		wantErr   error
		wantCalls int
	}{
		{name: "unknown id",
			arrange: func(*testing.T, *scheduler) string { return unknownExecutionID },
			wantErr: service.ErrExecutionNotFound},
		{name: "known after it started",
			arrange: func(t *testing.T, s *scheduler) string {
				t.Helper()
				id := schedule(t, s, "Release check").ID
				requireState(t, s, id, service.ExecutionStateRunning)
				return id
			},
			wantCalls: 1},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Arrange
			s, _ := newTestScheduler(t, newHeldRun(t, started).runner)
			id := tt.arrange(t, s)
			var (
				calls    int
				snapshot service.ExecutionSnapshot
				scenario *service.ScenarioState
			)

			// Act
			err := s.View(id, func(got service.ExecutionSnapshot, run *service.RunState) {
				calls++
				snapshot = got
				scenario = run.Scenario(sc[0].Id)
			})

			// Assert
			assert.Equal(t, tt.wantCalls, calls)
			if tt.wantErr != nil {
				require.ErrorIs(t, err, tt.wantErr)
				return
			}
			require.NoError(t, err)
			assert.Equal(t, id, snapshot.ID)
			assert.Equal(t, 2, snapshot.Count.Pending)
			assert.NotNil(t, scenario)
			assert.Equal(t, s.apiEvents.LastID(), snapshot.EventID)
		})
	}
}

func TestSchedulerWait(t *testing.T) {
	started, sc := runEvents()
	failedA := scenarioFinished(sc[0], service.OutcomeFailed, errBoom, 2)
	runFinished := service.RunFinishedEvent{At: atSecond(4)}
	var calls atomic.Int32
	scheduled := func(t *testing.T, s *scheduler) string {
		t.Helper()
		return schedule(t, s, "Release check").ID
	}
	tests := []struct {
		name      string
		runner    service.Runner
		arrange   func(t *testing.T, s *scheduler) string
		ctx       func(t *testing.T) context.Context
		wantID    bool
		wantState service.ExecutionState
		wantErr   error
	}{
		{name: "unknown id", runner: blockingRunner(&calls),
			arrange: func(*testing.T, *scheduler) string { return unknownExecutionID },
			ctx:     (*testing.T).Context, wantErr: service.ErrExecutionNotFound},
		{name: "the final snapshot and the run's error", runner: replayingRunner(errBoom, started, runFinished),
			arrange: scheduled, ctx: (*testing.T).Context, wantID: true, wantState: service.ExecutionStateErrored, wantErr: errBoom},
		{name: "a context that ends first", runner: blockingRunner(&calls),
			arrange: scheduled, ctx: cancelledContext, wantErr: context.Canceled},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Arrange
			s, _ := newTestScheduler(t, tt.runner)
			id := tt.arrange(t, s)

			// Act
			got, err := s.Wait(tt.ctx(t), id)

			// Assert
			assert.Equal(t, tt.wantID, got.ID == id)
			assert.Equal(t, tt.wantState, got.State)
			require.ErrorIs(t, err, tt.wantErr)
		})
	}

	t.Run("never a snapshot before the final one", func(t *testing.T) {
		// Arrange
		s, rec := newTestScheduler(t, replayingRunner(nil, started, failedA, runFinished))
		id := schedule(t, s, "Release check").ID

		// Act
		_, err := s.Wait(t.Context(), id)
		got, getErr := s.Get(id)

		// Assert
		require.NoError(t, err)
		require.NoError(t, getErr)
		assert.True(t, got.State.Finished())
		assert.Equal(t,
			recordedChange{Kind: service.ExecutionStateChanged, ID: id, State: service.ExecutionStateFailed},
			rec.last())
	})
}

func TestSchedulerStop(t *testing.T) {
	started, sc := runEvents()

	t.Run("cancels and waits for every unfinished execution", func(t *testing.T) {
		synctest.Test(t, func(t *testing.T) {
			// Arrange
			var calls atomic.Int32
			block := blockingRunner(&calls)
			pass := replayingRunner(nil, started,
				scenarioFinished(sc[0], service.OutcomePassed, nil, 2), scenarioFinished(sc[1], service.OutcomePassed, nil, 3),
				service.RunFinishedEvent{At: atSecond(4)})
			s, _ := newTestScheduler(t, newMockBasedRunner(func(ctx context.Context, plan service.RunPlan) error {
				if plan.Name == "finished" {
					return pass.Run(ctx, plan)
				}
				return block.Run(ctx, plan)
			}))
			sub := s.Subscribe("", nil)
			finished := schedule(t, s, "finished").ID
			first := schedule(t, s, "first").ID
			second := schedule(t, s, "second").ID
			synctest.Wait()

			// Act
			err := s.Stop(t.Context())
			_, scheduleErr := s.Schedule(t.Context(), spec(t, "late"))
			againErr := s.Stop(t.Context())

			// Assert
			require.NoError(t, err)
			assert.Equal(t, service.ExecutionStateComplete, stateOf(t, s, finished))
			assert.Equal(t, service.ExecutionStateStopped, stateOf(t, s, first))
			assert.Equal(t, service.ExecutionStateStopped, stateOf(t, s, second))
			_, open := received(sub)
			assert.False(t, open)
			require.ErrorIs(t, scheduleErr, service.ErrShuttingDown)
			require.NoError(t, againErr)
		})
	})

	t.Run("a context that ends first", func(t *testing.T) {
		synctest.Test(t, func(t *testing.T) {
			// Arrange
			run := newHeldRun(t)
			s, _ := newTestScheduler(t, run.runner)
			sub := s.Subscribe("", nil)
			id := schedule(t, s, "Release check").ID
			ctx, cancel := context.WithCancel(t.Context())
			defer cancel()
			stopped := make(chan error, 1)

			// Act
			go func() { stopped <- s.Stop(ctx) }()
			synctest.Wait()
			cancel()
			err := <-stopped

			// Assert
			require.ErrorIs(t, err, context.Canceled)
			require.EqualError(t, err, "wait for execution "+id+": context canceled")
			_, open := received(sub)
			assert.False(t, open)
			assert.Equal(t, service.ExecutionStateCancelling, stateOf(t, s, id))
			run.release()
			synctest.Wait()
			assert.Equal(t, service.ExecutionStateStopped, stateOf(t, s, id))
		})
	})

	t.Run("a second Stop after a completed one returns nil at once", func(t *testing.T) {
		synctest.Test(t, func(t *testing.T) {
			// Arrange
			var calls atomic.Int32
			s, _ := newTestScheduler(t, blockingRunner(&calls))
			sub := s.Subscribe("", nil)
			schedule(t, s, "Release check")
			synctest.Wait()
			require.NoError(t, s.Stop(t.Context()))
			stopped := make(chan error, 1)

			// Act
			go func() { stopped <- s.Stop(t.Context()) }()
			synctest.Wait()

			// Assert
			select {
			case err := <-stopped:
				require.NoError(t, err)
			default:
				require.FailNow(t, "the second Stop blocked")
			}
			_, open := received(sub)
			assert.False(t, open)
		})
	})

	t.Run("a second Stop after one cut short waits for the cancelled runs", func(t *testing.T) {
		synctest.Test(t, func(t *testing.T) {
			// Arrange
			s, _ := newTestScheduler(t, newMockBasedRunner(func(ctx context.Context, plan service.RunPlan) error {
				<-ctx.Done()
				time.Sleep(100 * time.Millisecond)
				plan.Events.Close()
				return ctx.Err()
			}))
			id := schedule(t, s, "Release check").ID
			synctest.Wait()
			short, cancel := context.WithTimeout(t.Context(), 50*time.Millisecond)
			defer cancel()
			firstErr := s.Stop(short)
			start := time.Now()

			// Act
			err := s.Stop(t.Context())

			// Assert
			require.EqualError(t, firstErr, "wait for execution "+id+": context deadline exceeded")
			require.NoError(t, err)
			assert.Equal(t, 50*time.Millisecond, time.Since(start))
			assert.Equal(t, service.ExecutionStateStopped, stateOf(t, s, id))
		})
	})

	t.Run("while a run's publisher waits on the execution", func(t *testing.T) {
		synctest.Test(t, func(t *testing.T) {
			// Arrange
			publishing := make(chan struct{})
			s, _ := newTestScheduler(t, floodingRunner(publishing))
			id := schedule(t, s, "Release check").ID
			<-publishing

			// Act
			err := s.Stop(t.Context())

			// Assert
			require.NoError(t, err)
			assert.Equal(t, service.ExecutionStateStopped, stateOf(t, s, id))
		})
	})
}

func TestSchedulerCancelDuringAPublish(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		// Arrange
		gate, publishing := make(chan struct{}), make(chan struct{})
		s, _ := newTestScheduler(t, floodingRunner(publishing))
		given := spec(t, "Release check")
		given.Observers = []service.Observer{func(envelopes <-chan event.Envelope[service.Event]) {
			<-envelopes
			<-gate
			for range envelopes { //nolint:revive // drains what the run still publishes
			}
		}}
		scheduled, err := s.Schedule(t.Context(), given)
		require.NoError(t, err)
		synctest.Wait()

		// Act
		got, cancelErr := s.Cancel(scheduled.ID)
		synctest.Wait()
		held := stateOf(t, s, scheduled.ID)
		close(gate)
		synctest.Wait()

		// Assert
		require.NoError(t, cancelErr)
		assert.Equal(t, service.ExecutionStateCancelling, got.State)
		assert.Equal(t, service.ExecutionStateCancelling, held)
		assert.Equal(t, service.ExecutionStateStopped, stateOf(t, s, scheduled.ID))
	})
}

func TestSchedulerSnapshotEventID(t *testing.T) {
	started, sc := runEvents()
	synctest.Test(t, func(t *testing.T) {
		// Arrange
		step := make(chan struct{})
		s, _ := newTestScheduler(t, newMockBasedRunner(func(_ context.Context, plan service.RunPlan) error {
			plan.Events.Publish(started)
			<-step
			plan.Events.Publish(scenarioStarted(sc[0], 1))
			<-step
			plan.Events.Close()
			return nil
		}))
		sub := s.Subscribe("", nil)
		var viewed service.ExecutionSnapshot

		// Act
		id := schedule(t, s, "Release check").ID
		synctest.Wait()
		first, _ := received(sub)
		afterStarted, err := s.Get(id)
		viewErr := s.View(id, func(got service.ExecutionSnapshot, _ *service.RunState) { viewed = got })
		step <- struct{}{}
		synctest.Wait()
		next, _ := received(sub)
		afterScenario, nextErr := s.Get(id)
		step <- struct{}{}

		// Assert
		require.NoError(t, err)
		require.NoError(t, viewErr)
		require.NoError(t, nextErr)
		assert.Equal(t, kindNames(service.ExecutionCreated, service.ExecutionStateChanged,
			service.ScenarioStateChanged, service.ScenarioStateChanged), eventKinds(first))
		assert.Equal(t, lastIDOf(first), afterStarted.EventID)
		assert.Equal(t, lastIDOf(first), viewed.EventID)
		assert.Equal(t, 2, viewed.Count.Pending)
		assert.Equal(t, kindNames(service.ScenarioStateChanged, service.ExecutionCountsChanged), eventKinds(next))
		assert.Equal(t, lastIDOf(next), afterScenario.EventID)
		assert.Equal(t, 1, afterScenario.Count.Running)
	})
}

func TestSchedulerSubscribe(t *testing.T) {
	type envelopes = []event.Envelope[service.APIEvent]
	fromNow := func(envelopes) string { return "" }
	everything := func(string) func(service.APIEvent) bool { return nil }
	tests := []struct {
		name   string
		from   func(before envelopes) string
		accept func(x string) func(service.APIEvent) bool
		want   func(all []seenEnvelope) []seenEnvelope
	}{
		{name: "nil accept: every event of two executions", from: fromNow, accept: everything,
			want: func(all []seenEnvelope) []seenEnvelope { return all[2:] }},
		{name: "accept by execution id: only that execution's", from: fromNow,
			accept: func(x string) func(service.APIEvent) bool {
				return func(e service.APIEvent) bool { return e.ExecutionID == x }
			},
			want: func(all []seenEnvelope) []seenEnvelope { return all[4:] }},
		{name: "from an id in the ring: what followed it", accept: everything,
			from: func(before envelopes) string { return before[0].ID },
			want: func(all []seenEnvelope) []seenEnvelope { return all[1:] }},
		{name: "from an unknown id: one envelope with Reset true", accept: everything,
			from: func(envelopes) string { return unknownExecutionID },
			want: func(all []seenEnvelope) []seenEnvelope {
				return append([]seenEnvelope{{ID: all[1].ID, Reset: true}}, all[2:]...)
			}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				// Arrange
				s, _ := newTestScheduler(t, refusingRunner(errBoom))
				probe := s.Subscribe("", nil)
				x := schedule(t, s, "x").ID
				synctest.Wait()
				before, _ := received(probe)
				require.Len(t, before, 2)

				// Act
				sub := s.Subscribe(tt.from(before), tt.accept(x))
				schedule(t, s, "y")
				synctest.Wait()
				require.NoError(t, s.Remove(x))
				got, open := received(sub)

				// Assert
				after, _ := received(probe)
				all := seen(append(before, after...))
				require.Len(t, all, 5)
				assert.True(t, open)
				assert.Equal(t, tt.want(all), seen(got))
			})
		})
	}

	t.Run("a subscriber is not dropped by events it refuses", func(t *testing.T) {
		synctest.Test(t, func(t *testing.T) {
			// Arrange
			s, _ := newTestScheduler(t, refusingRunner(errBoom))
			sub := s.Subscribe("", func(e service.APIEvent) bool { return e.ExecutionID != "x" })

			// Act
			for range subscriberBuffer + 1 {
				s.publish(service.ExecutionChange{Kind: service.ExecutionCountsChanged, Execution: service.ExecutionSnapshot{ID: "x"}})
			}
			s.publish(service.ExecutionChange{Kind: service.ExecutionCountsChanged, Execution: service.ExecutionSnapshot{ID: "y"}})
			got, open := received(sub)

			// Assert
			assert.True(t, open)
			require.Len(t, got, 1)
			assert.Equal(t, "y", got[0].Event.ExecutionID)
		})
	})
}
