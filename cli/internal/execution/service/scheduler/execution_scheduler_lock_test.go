package scheduler

import (
	"context"
	"errors"
	"os"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/raitonbl/sauron/cli/internal/execution/model"
	"github.com/raitonbl/sauron/cli/internal/execution/service"
)

const testProject = "smoke"

// A source over a fresh folder whose release counts its calls.
func newTestSource(t *testing.T, project string, released *atomic.Int32) *service.ProjectSource {
	t.Helper()
	root, err := os.OpenRoot(t.TempDir())
	require.NoError(t, err)
	return service.NewProjectSource(model.Project{Name: project, Commit: "c0ffee"}, root, func() error {
		released.Add(1)
		return nil
	})
}

func projectSpec(t *testing.T, project, name string, open func(context.Context, string) (*service.ProjectSource, error)) service.ExecutionSpec {
	t.Helper()
	given := spec(t, name)
	given.Project, given.Open = project, open
	return given
}

func TestSchedulerScheduleOpensTheProject(t *testing.T) {
	t.Run("the plan reads the source Open gave, closed when the run ends", func(t *testing.T) {
		// Arrange
		var released atomic.Int32
		src := newTestSource(t, testProject, &released)
		plans := make(chan service.RunPlan, 1)
		s, _ := newTestScheduler(t, newMockBasedRunner(func(_ context.Context, plan service.RunPlan) error {
			plans <- plan
			plan.Events.Close()
			return nil
		}))
		var gotDir *string
		given := projectSpec(t, testProject, "Release check", func(_ context.Context, dir string) (*service.ProjectSource, error) {
			gotDir = &dir
			return src, nil
		})
		given.Commit, given.Scenarios = "c0ffee", []string{"a.feature", "b.feature:Deploy"}

		// Act
		got, err := s.Schedule(t.Context(), given)

		// Assert
		require.NoError(t, err)
		require.NotNil(t, gotDir)
		assert.Empty(t, *gotDir)
		assert.Equal(t, testProject, got.Project)
		assert.Equal(t, "c0ffee", got.Commit)
		assert.Equal(t, []string{"a.feature", "b.feature:Deploy"}, got.Scenarios)
		plan := <-plans
		assert.Same(t, src, plan.Source)
		assert.Equal(t, model.Selection{"a.feature": nil, "b.feature": {"Deploy"}}, plan.Selection)
		_, _ = s.Wait(t.Context(), got.ID)
		assert.Equal(t, int32(1), released.Load())
	})

	t.Run("an Open that fails refuses the execution", func(t *testing.T) {
		// Arrange
		var calls atomic.Int32
		s, rec := newTestScheduler(t, blockingRunner(&calls))
		given := projectSpec(t, testProject, "Release check", func(context.Context, string) (*service.ProjectSource, error) {
			return nil, service.ErrProjectNotFound
		})

		// Act
		_, err := s.Schedule(t.Context(), given)

		// Assert
		require.ErrorIs(t, err, service.ErrProjectNotFound)
		all, _ := s.List()
		assert.Empty(t, all)
		assert.Empty(t, rec.changes)
		assert.Zero(t, calls.Load())
	})

	t.Run("a refused selection opens nothing", func(t *testing.T) {
		// Arrange
		var calls, opened atomic.Int32
		s, _ := newTestScheduler(t, blockingRunner(&calls))
		given := projectSpec(t, testProject, "Release check", func(context.Context, string) (*service.ProjectSource, error) {
			opened.Add(1)
			return nil, nil
		})
		given.Scenarios = []string{"a/b/c.feature"}

		// Act
		_, err := s.Schedule(t.Context(), given)

		// Assert
		require.EqualError(t, err, `scheduler: "a/b/c.feature": a feature file's name, or a folder of the project and the name, / separated`)
		assert.Zero(t, opened.Load())
	})

	t.Run("a source opened while the scheduler stopped is closed", func(t *testing.T) {
		// Arrange
		var calls, released atomic.Int32
		s, _ := newTestScheduler(t, blockingRunner(&calls))
		given := projectSpec(t, testProject, "Release check", func(context.Context, string) (*service.ProjectSource, error) {
			require.NoError(t, s.Stop(t.Context()))
			return newTestSource(t, testProject, &released), nil
		})

		// Act
		_, err := s.Schedule(t.Context(), given)

		// Assert
		require.ErrorIs(t, err, service.ErrShuttingDown)
		assert.Equal(t, int32(1), released.Load())
	})
}

func TestSchedulerConflictsPerProject(t *testing.T) {
	tests := []struct {
		name     string
		existing string
		project  string
		want     []error
	}{
		{name: "a name of the same project clashes", existing: testProject, project: testProject, want: []error{service.ErrNameTaken}},
		{name: "a name of another project is free", existing: "other", project: testProject},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Arrange
			var calls atomic.Int32
			s, _ := newTestScheduler(t, blockingRunner(&calls))
			_, err := s.Schedule(t.Context(), projectSpec(t, tt.existing, "Release check", nil))
			require.NoError(t, err)

			// Act
			got, err := s.Conflicts(tt.project, "Release check")
			_, scheduleErr := s.Schedule(t.Context(), projectSpec(t, tt.project, "Release check", nil))

			// Assert
			require.NoError(t, err)
			requireErrorsAre(t, tt.want, got)
			if len(tt.want) == 0 {
				assert.NoError(t, scheduleErr)
				return
			}
			assert.ErrorIs(t, scheduleErr, service.ErrNameTaken)
		})
	}
}

func TestSchedulerRemoveProject(t *testing.T) {
	errThen := errors.New("folder busy")
	// An execution named "Running" runs until it is cancelled; any other ends at once.
	runner := newMockBasedRunner(func(ctx context.Context, plan service.RunPlan) error {
		if plan.Name == "Running" {
			<-ctx.Done()
		}
		plan.Events.Close()
		return nil
	})
	scheduled := func(project, name string) func(t *testing.T, s *scheduler) {
		return func(t *testing.T, s *scheduler) {
			t.Helper()
			got, err := s.Schedule(t.Context(), projectSpec(t, project, name, nil))
			require.NoError(t, err)
			if name != "Running" {
				_, _ = s.Wait(t.Context(), got.ID)
			}
		}
	}
	tests := []struct {
		name        string
		arrange     []func(t *testing.T, s *scheduler)
		then        error
		wantErr     error
		wantThen    bool
		wantListed  int
		wantDeleted int
	}{
		{name: "no execution", wantThen: true},
		{name: "its finished executions go first", arrange: []func(*testing.T, *scheduler){scheduled(testProject, "Done")}, wantThen: true, wantDeleted: 1},
		{name: "another project's stay", arrange: []func(*testing.T, *scheduler){scheduled("other", "Done")}, wantThen: true, wantListed: 1},
		{
			name:    "an unfinished execution refuses it and removes nothing",
			arrange: []func(*testing.T, *scheduler){scheduled(testProject, "Done"), scheduled(testProject, "Running")},
			wantErr: service.ErrProjectRunning, wantListed: 2,
		},
		{name: "then's error is returned", then: errThen, wantErr: errThen, wantThen: true},
		{
			name:    "shutting down",
			arrange: []func(*testing.T, *scheduler){func(t *testing.T, s *scheduler) { t.Helper(); require.NoError(t, s.Stop(t.Context())) }},
			wantErr: service.ErrShuttingDown,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Arrange
			s, rec := newTestScheduler(t, runner)
			for _, arrange := range tt.arrange {
				arrange(t, s)
			}
			before := len(rec.changes)
			var ran bool

			// Act
			err := s.RemoveProject(testProject, func() error {
				ran = true
				return tt.then
			})

			// Assert
			require.ErrorIs(t, err, tt.wantErr)
			assert.Equal(t, tt.wantThen, ran)
			all, _ := s.List()
			assert.Len(t, all, tt.wantListed)
			assert.Equal(t, tt.wantDeleted, deletedSince(rec, before))
		})
	}
}

func deletedSince(rec *recorder, from int) int {
	rec.mu.Lock()
	defer rec.mu.Unlock()
	n := 0
	for _, c := range rec.changes[from:] {
		if c.Kind == model.ExecutionDeleted {
			n++
		}
	}
	return n
}

// A removal waits for a Schedule that is opening the project, then sees its execution.
func TestSchedulerRemoveProjectWaitsForAnOpeningSchedule(t *testing.T) {
	// Arrange
	var calls atomic.Int32
	s, _ := newTestScheduler(t, blockingRunner(&calls))
	opening, proceed := make(chan struct{}), make(chan struct{})
	given := projectSpec(t, testProject, "Release check", func(context.Context, string) (*service.ProjectSource, error) {
		close(opening)
		<-proceed
		return nil, nil
	})
	scheduled := make(chan error, 1)
	go func() {
		_, err := s.Schedule(t.Context(), given)
		scheduled <- err
	}()
	<-opening
	removed := make(chan error, 1)
	var ran atomic.Bool

	// Act
	go func() { removed <- s.RemoveProject(testProject, func() error { ran.Store(true); return nil }) }()

	// Assert
	select {
	case err := <-removed:
		require.FailNow(t, "the removal did not wait for the schedule", "%v", err)
	case <-time.After(20 * time.Millisecond):
	}
	close(proceed)
	require.NoError(t, <-scheduled)
	require.ErrorIs(t, <-removed, service.ErrProjectRunning)
	assert.False(t, ran.Load())
}

// Run with -race: whichever wins, a registered execution never reads a deleted project.
func TestSchedulerScheduleAndRemoveProjectRace(t *testing.T) {
	for range 50 {
		// Arrange
		var calls atomic.Int32
		s, _ := newTestScheduler(t, blockingRunner(&calls))
		var mu sync.Mutex
		deleted := false
		given := projectSpec(t, testProject, "Release check", func(context.Context, string) (*service.ProjectSource, error) {
			mu.Lock()
			defer mu.Unlock()
			if deleted {
				return nil, service.ErrProjectNotFound
			}
			return nil, nil
		})
		start := make(chan struct{})
		var scheduleErr, removeErr error
		var wg sync.WaitGroup

		// Act
		wg.Go(func() { <-start; _, scheduleErr = s.Schedule(t.Context(), given) })
		wg.Go(func() {
			<-start
			removeErr = s.RemoveProject(testProject, func() error {
				mu.Lock()
				defer mu.Unlock()
				deleted = true
				return nil
			})
		})
		close(start)
		wg.Wait()

		// Assert
		if scheduleErr == nil {
			require.ErrorIs(t, removeErr, service.ErrProjectRunning)
			require.False(t, deleted)
		} else {
			require.ErrorIs(t, scheduleErr, service.ErrProjectNotFound)
			require.NoError(t, removeErr)
		}
		require.NoError(t, s.Stop(t.Context()))
	}
}
