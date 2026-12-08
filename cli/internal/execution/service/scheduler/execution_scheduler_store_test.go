package scheduler

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"slices"
	"sync/atomic"
	"testing"
	"testing/synctest"
	"time"

	"github.com/alitto/pond/v2"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.uber.org/zap"
	"go.uber.org/zap/zapcore"
	"go.uber.org/zap/zaptest/observer"

	"github.com/raitonbl/sauron/cli/internal/app/config"
	"github.com/raitonbl/sauron/cli/internal/execution/model"
	"github.com/raitonbl/sauron/cli/internal/execution/service"
	"github.com/raitonbl/sauron/cli/internal/execution/service/store"
)

var testCache = config.ExecutionCache{NumberOfRecords: 10, MaximumDuration: 72 * time.Hour}

func readRecord(t *testing.T, dir, project, id string) store.Record {
	t.Helper()
	content, err := os.ReadFile(filepath.Join(dir, project, id, "execution.json"))
	require.NoError(t, err)
	var r store.Record
	require.NoError(t, json.Unmarshal(content, &r))
	return r
}

// A finished record of project on disk, completed at completion.
func seedRecord(t *testing.T, dir, project, id, name string, state model.ExecutionState, completion time.Time) {
	t.Helper()
	st := store.New(dir)
	_, err := st.Make(project, id)
	require.NoError(t, err)
	require.NoError(t, st.Save(store.Record{Execution: model.ExecutionSnapshot{
		ID: id, Name: name, Project: project, State: state, CreationDate: completion.Add(-time.Minute), CompletionDate: completion,
	}}))
}

// Every scenario passes.
func passingRunner() service.Runner {
	started, sc := runEvents()
	return replayingRunner(nil,
		started,
		scenarioStarted(sc[0], 1), scenarioFinished(sc[0], model.OutcomePassed, nil, 2),
		scenarioStarted(sc[1], 3), scenarioFinished(sc[1], model.OutcomePassed, nil, 4),
		model.RunFinishedEvent{At: atSecond(5)},
	)
}

func ids(snapshots []model.ExecutionSnapshot) []string {
	var out []string
	for _, s := range snapshots {
		out = append(out, s.ID)
	}
	return out
}

func TestSchedulerScheduleWithAStore(t *testing.T) {
	t.Run("Open gets the execution's folder, the report goes in it, the record is saved at creation", func(t *testing.T) {
		// Arrange
		dir := t.TempDir()
		run := newHeldRun(t)
		s, _ := newTestStoreScheduler(t, run.runner, testCache, dir)
		var opened string
		given := projectSpec(t, testProject, "Release check", func(_ context.Context, folder string) (*service.ProjectSource, error) {
			opened = folder
			return nil, nil
		})
		given.ReportDirectory = ""

		// Act
		got, err := s.Schedule(t.Context(), given)

		// Assert
		require.NoError(t, err)
		folder := filepath.Join(dir, testProject, got.ID)
		assert.Equal(t, folder, opened)
		assert.Equal(t, filepath.Join(folder, "report"), got.ReportDirectory)
		record := readRecord(t, dir, testProject, got.ID)
		assert.Equal(t, model.ExecutionStateStarting, record.Execution.State)
		assert.Equal(t, "Release check", record.Execution.Name)
		// The final save ends before the folder is cleaned up.
		_, _ = s.Cancel(got.ID)
		run.release()
		require.Eventually(t, func() bool {
			return readRecord(t, dir, testProject, got.ID).Execution.State == model.ExecutionStateStopped
		}, time.Second, time.Millisecond)
	})

	t.Run("the final record is saved when the run ends", func(t *testing.T) {
		// Arrange
		dir := t.TempDir()
		s, _ := newTestStoreScheduler(t, passingRunner(), testCache, dir)
		given := projectSpec(t, testProject, "Release check", nil)
		given.ReportDirectory = ""

		// Act
		got, err := s.Schedule(t.Context(), given)
		require.NoError(t, err)
		_, _ = s.Wait(t.Context(), got.ID)

		// Assert
		require.Eventually(t, func() bool {
			return readRecord(t, dir, testProject, got.ID).Execution.State == model.ExecutionStateComplete
		}, time.Second, time.Millisecond)
		record := readRecord(t, dir, testProject, got.ID)
		require.NotNil(t, record.Run)
		assert.Equal(t, 2, record.Run.Count.Passed)
		assert.NotNil(t, record.Run.Scenario(testScenarioA))
	})

	t.Run("an Open that fails leaves no execution, and its folder goes at the next purge", func(t *testing.T) {
		// Arrange
		dir := t.TempDir()
		var calls atomic.Int32
		s, _ := newTestStoreScheduler(t, blockingRunner(&calls), testCache, dir)
		given := projectSpec(t, testProject, "Release check", func(context.Context, string) (*service.ProjectSource, error) {
			return nil, service.ErrProjectNotFound
		})

		// Act
		_, err := s.Schedule(t.Context(), given)

		// Assert
		require.ErrorIs(t, err, service.ErrProjectNotFound)
		records, loadErr := store.New(dir).Load()
		require.NoError(t, loadErr)
		assert.Empty(t, records)
		s.purge()
		assert.Empty(t, storeEntries(t, dir, testProject))
	})
}

func TestSchedulerRemoveWithAStore(t *testing.T) {
	t.Run("Remove deletes the execution's folder and leaves no trash", func(t *testing.T) {
		// Arrange
		dir := t.TempDir()
		s, _ := newTestStoreScheduler(t, refusingRunner(nil), testCache, dir)
		got, err := s.Schedule(t.Context(), projectSpec(t, testProject, "Release check", nil))
		require.NoError(t, err)
		_, _ = s.Wait(t.Context(), got.ID)

		// Act
		err = s.Remove(got.ID)

		// Assert
		require.NoError(t, err)
		assert.Empty(t, storeEntries(t, dir, testProject))
	})

	t.Run("RemoveProject deletes the project's folder before then", func(t *testing.T) {
		// Arrange
		dir := t.TempDir()
		s, _ := newTestStoreScheduler(t, refusingRunner(nil), testCache, dir)
		got, err := s.Schedule(t.Context(), projectSpec(t, testProject, "Release check", nil))
		require.NoError(t, err)
		_, _ = s.Wait(t.Context(), got.ID)
		var folderLeft bool

		// Act
		err = s.RemoveProject(testProject, func() error {
			_, statErr := os.Stat(filepath.Join(dir, testProject))
			folderLeft = statErr == nil
			return nil
		})

		// Assert
		require.NoError(t, err)
		assert.False(t, folderLeft)
	})

	t.Run("RemoveProject accepts a nil then", func(t *testing.T) {
		// Arrange
		dir := t.TempDir()
		s, _ := newTestStoreScheduler(t, refusingRunner(nil), testCache, dir)
		got, err := s.Schedule(t.Context(), projectSpec(t, testProject, "Release check", nil))
		require.NoError(t, err)
		_, _ = s.Wait(t.Context(), got.ID)

		// Act
		err = s.RemoveProject(testProject, nil)

		// Assert
		require.NoError(t, err)
		assert.NoDirExists(t, filepath.Join(dir, testProject))
	})
}

// A finished execution whose folder is in the store.
func finishedStoreExecution(t *testing.T, s *scheduler) model.ExecutionSnapshot {
	t.Helper()
	given := projectSpec(t, testProject, "Release check", nil)
	given.ReportDirectory = ""
	scheduled, err := s.Schedule(t.Context(), given)
	require.NoError(t, err)
	_, _ = s.Wait(t.Context(), scheduled.ID)
	return scheduled
}

// The entries of the project's folder in the store, trash included.
func storeEntries(t *testing.T, dir, project string) []string {
	t.Helper()
	entries, err := os.ReadDir(filepath.Join(dir, project))
	require.NoError(t, err)
	var names []string
	for _, e := range entries {
		names = append(names, e.Name())
	}
	return names
}

// The folder is moved out of the store before the execution is forgotten, so a failed move can be retried.
func TestSchedulerRemoveKeepsTheExecutionWhenItsFolderStays(t *testing.T) {
	// Arrange
	dir := t.TempDir()
	s, _ := newTestStoreScheduler(t, refusingRunner(nil), testCache, dir)
	scheduled := finishedStoreExecution(t, s)
	project := filepath.Join(dir, testProject)
	require.NoError(t, os.Chmod(project, 0o500))
	t.Cleanup(func() { _ = os.Chmod(project, 0o755) })
	if os.Mkdir(filepath.Join(project, "probe"), 0o755) == nil {
		t.Skip("the folder's mode does not stop a rename here")
	}

	// Act
	err := s.Remove(scheduled.ID)
	_, listedErr := s.Get(scheduled.ID)
	require.NoError(t, os.Chmod(project, 0o755))
	retryErr := s.Remove(scheduled.ID)

	// Assert
	require.Error(t, err)
	require.NoError(t, listedErr, "a failed delete leaves the execution listed")
	require.NoError(t, retryErr)
	assert.Empty(t, storeEntries(t, dir, testProject))
	_, getErr := s.Get(scheduled.ID)
	require.ErrorIs(t, getErr, service.ErrExecutionNotFound)
}

// A purge that fails is logged and leaves the trash for the next one; the execution is removed all the same.
func TestSchedulerRemoveLeavesAFolderThePurgeCannotDelete(t *testing.T) {
	// Arrange
	dir := t.TempDir()
	s, _ := newTestStoreScheduler(t, refusingRunner(nil), testCache, dir)
	pool := pond.NewPool(0)
	s.submitToAppPondPool = pool.Go
	scheduled := finishedStoreExecution(t, s)
	// Wait returns before the run's own prune: its purge would race the one under test and log a second time.
	pool.StopAndWait()
	core, logs := observer.New(zapcore.WarnLevel)
	s.logger = zap.New(core)
	locked := filepath.Join(scheduled.ReportDirectory, "scenario")
	require.NoError(t, os.MkdirAll(locked, 0o755))
	require.NoError(t, os.WriteFile(filepath.Join(locked, "bdd.txt"), []byte("x"), 0o600))
	require.NoError(t, os.Chmod(locked, 0o500))
	trash := filepath.Join(dir, testProject, "."+scheduled.ID+".deleted")
	t.Cleanup(func() {
		_ = os.Chmod(locked, 0o755)
		_ = os.Chmod(filepath.Join(trash, "report", "scenario"), 0o755)
	})
	if os.Remove(filepath.Join(locked, "bdd.txt")) == nil {
		t.Skip("the folder's mode does not stop a delete here")
	}

	// Act
	err := s.Remove(scheduled.ID)

	// Assert
	require.NoError(t, err)
	_, getErr := s.Get(scheduled.ID)
	require.ErrorIs(t, getErr, service.ErrExecutionNotFound)
	assert.DirExists(t, trash)
	require.Equal(t, 1, logs.Len())
	assert.Equal(t, "purge the deleted executions", logs.All()[0].Message)
	require.NoError(t, os.Chmod(filepath.Join(trash, "report", "scenario"), 0o755))
	s.purge()
	assert.Empty(t, storeEntries(t, dir, testProject), "the next purge removes it")
}

func TestSchedulerPrunesTheProjectWhenAnExecutionFinishes(t *testing.T) {
	// Arrange
	dir := t.TempDir()
	s, rec := newTestStoreScheduler(t, refusingRunner(nil), config.ExecutionCache{NumberOfRecords: 1, MaximumDuration: time.Hour}, dir)
	// Each reading a second later, so no two executions finish at once.
	var tick atomic.Int64
	s.now = func() time.Time { return testNow.Add(time.Duration(tick.Add(1)) * time.Second) }
	other, err := s.Schedule(t.Context(), projectSpec(t, "other", "First", nil))
	require.NoError(t, err)
	_, _ = s.Wait(t.Context(), other.ID)
	first, err := s.Schedule(t.Context(), projectSpec(t, testProject, "First", nil))
	require.NoError(t, err)
	_, _ = s.Wait(t.Context(), first.ID)
	requireListed(t, s, other.ID, first.ID)

	// Act
	second, err := s.Schedule(t.Context(), projectSpec(t, testProject, "Second", nil))
	require.NoError(t, err)
	_, _ = s.Wait(t.Context(), second.ID)

	// Assert
	requireListed(t, s, other.ID, second.ID)
	require.Eventually(t, func() bool {
		return slices.Equal(storeEntries(t, dir, testProject), []string{second.ID})
	}, time.Second, time.Millisecond, "no folder and no trash of the pruned execution is left")
	assert.DirExists(t, filepath.Join(dir, "other", other.ID))
	assert.Equal(t, 1, deletedSince(rec, 0))
	conflicts, err := s.Conflicts(testProject, "First")
	require.NoError(t, err)
	assert.Empty(t, conflicts, "a pruned name is free")
}

func requireListed(t *testing.T, s *scheduler, want ...string) {
	t.Helper()
	require.Eventually(t, func() bool {
		all, _ := s.List()
		return slices.Equal(ids(all), slices.Sorted(slices.Values(want)))
	}, time.Second, time.Millisecond)
}

func TestSchedulerStartRecoversTheStore(t *testing.T) {
	const (
		running = "01JDZ8RUNNING0000000000000"
		kept    = "01JDZ8KEPT0000000000000000"
		expired = "01JDZ8EXPIRED0000000000000"
	)
	tests := []struct {
		name       string
		id         string
		state      model.ExecutionState
		completion time.Time
		wantListed bool
		wantState  model.ExecutionState
		wantError  string
	}{
		{name: "an unfinished execution ends errored, interrupted", id: running, state: model.ExecutionStateRunning,
			wantListed: true, wantState: model.ExecutionStateErrored, wantError: "interrupted: Sauron stopped"},
		{name: "a finished execution within the limits is kept", id: kept, state: model.ExecutionStateComplete,
			completion: time.Now().Add(-time.Hour), wantListed: true, wantState: model.ExecutionStateComplete},
		{name: "a finished execution past the duration is pruned", id: expired, state: model.ExecutionStateFailed,
			completion: time.Now().Add(-100 * time.Hour)},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Arrange
			dir := t.TempDir()
			seedRecord(t, dir, testProject, tt.id, "Release check", tt.state, tt.completion)
			var calls atomic.Int32
			s, _ := newTestStoreScheduler(t, blockingRunner(&calls), testCache, dir)

			// Act
			err := s.start(t.Context())

			// Assert
			require.NoError(t, err)
			got, getErr := s.Get(tt.id)
			conflicts, conflictsErr := s.Conflicts(testProject, "Release check")
			require.NoError(t, conflictsErr)
			if !tt.wantListed {
				require.ErrorIs(t, getErr, service.ErrExecutionNotFound)
				assert.NoDirExists(t, filepath.Join(dir, testProject, tt.id))
				assert.Empty(t, conflicts)
				return
			}
			require.NoError(t, getErr)
			assert.Equal(t, tt.wantState, got.State)
			assert.Equal(t, tt.wantError, got.Error)
			assert.Equal(t, []error{service.ErrNameTaken}, conflicts)
			_, waitErr := s.Wait(t.Context(), tt.id)
			require.NoError(t, waitErr)
			require.NoError(t, s.Remove(tt.id))
			assert.NoDirExists(t, filepath.Join(dir, testProject, tt.id))
		})
	}
}

func TestSchedulerStartPurgesWhatACrashLeft(t *testing.T) {
	// Arrange
	dir := t.TempDir()
	const id = "01JDZ8KEPT0000000000000000"
	seedRecord(t, dir, testProject, id, "Release check", model.ExecutionStateComplete, time.Now())
	trash := filepath.Join(dir, testProject, ".01JDZ8GONE0000000000000000.deleted")
	require.NoError(t, os.MkdirAll(filepath.Join(trash, "report"), 0o755))
	var calls atomic.Int32
	s, _ := newTestStoreScheduler(t, blockingRunner(&calls), testCache, dir)

	// Act
	err := s.start(t.Context())

	// Assert
	require.NoError(t, err)
	assert.Equal(t, []string{id}, storeEntries(t, dir, testProject))
	_, getErr := s.Get(id)
	require.NoError(t, getErr)
}

func TestSchedulerStartLogsAnUnreadableStore(t *testing.T) {
	// Arrange
	dir := t.TempDir()
	seedRecord(t, dir, testProject, "01JDZ8KEPT0000000000000000", "Release check", model.ExecutionStateComplete, time.Now())
	broken := filepath.Join(dir, testProject, "01JDZ8BROKEN00000000000000")
	require.NoError(t, os.MkdirAll(broken, 0o755))
	require.NoError(t, os.WriteFile(filepath.Join(broken, "execution.json"), []byte("{"), 0o600))
	core, logs := observer.New(zapcore.WarnLevel)
	var calls atomic.Int32
	s, _ := newTestStoreScheduler(t, blockingRunner(&calls), testCache, dir)
	s.logger = zap.New(core)

	// Act
	err := s.start(t.Context())

	// Assert
	require.NoError(t, err)
	all, _ := s.List()
	assert.Equal(t, []string{"01JDZ8KEPT0000000000000000"}, ids(all))
	require.Equal(t, 1, logs.Len())
	assert.Contains(t, logs.All()[0].ContextMap()["error"], "01JDZ8BROKEN00000000000000")
	assert.DirExists(t, broken)
}

// The sweep ends with Stop: the bubble would otherwise never empty.
func TestSchedulerSweepsEveryHour(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		// Arrange
		dir := t.TempDir()
		const id = "01JDZ8KEPT0000000000000000"
		seedRecord(t, dir, testProject, id, "Release check", model.ExecutionStateComplete, time.Now().Add(-90*time.Minute))
		var calls atomic.Int32
		s, _ := newTestStoreScheduler(t, blockingRunner(&calls), config.ExecutionCache{NumberOfRecords: 10, MaximumDuration: 2 * time.Hour}, dir)
		require.NoError(t, s.start(t.Context()))
		_, err := s.Get(id)
		require.NoError(t, err)

		// Act
		time.Sleep(time.Hour + time.Second)
		synctest.Wait()

		// Assert
		_, err = s.Get(id)
		require.ErrorIs(t, err, service.ErrExecutionNotFound)
		assert.NoDirExists(t, filepath.Join(dir, testProject, id))
	})
}

func TestSchedulerStartRefusedByAStoppedPool(t *testing.T) {
	// Arrange
	var calls atomic.Int32
	s, _ := newTestStoreScheduler(t, blockingRunner(&calls), testCache, t.TempDir())
	stopped := pond.NewPool(0)
	stopped.StopAndWait()
	s.submitToAppPondPool = stopped.Go

	// Act
	err := s.start(t.Context())

	// Assert
	require.ErrorIs(t, err, pond.ErrPoolStopped)
}
