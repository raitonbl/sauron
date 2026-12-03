package scheduler

import (
	"context"
	"sync/atomic"
	"testing"
	"time"

	"github.com/alitto/pond/v2"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.uber.org/fx"
	"go.uber.org/fx/fxtest"
	"go.uber.org/zap"

	"github.com/raitonbl/sauron/cli/internal/app/config"
	"github.com/raitonbl/sauron/cli/internal/execution/model"
	"github.com/raitonbl/sauron/cli/internal/execution/service"
	"github.com/raitonbl/sauron/cli/internal/execution/service/store"
)

func TestNewFxOption(t *testing.T) {
	// Arrange
	var got service.ExecutionService
	app := fxtest.New(t,
		fx.Provide(func() service.Runner { return refusingRunner(nil) }),
		fx.Supply(service.APIEventEncoder((&recorder{}).encode), config.Configuration{}, zap.NewNop()),
		fx.Provide(fx.Annotate(func() pond.Pool { return pond.NewPool(0, pond.WithoutPanicRecovery()) },
			fx.ResultTags(`name:"appPondPool"`))),
		NewFxOption(),
		fx.Populate(&got),
	)
	app.RequireStart()
	defer app.RequireStop()

	// Act
	scheduled, err := got.Schedule(t.Context(), spec(t, "Release check"))
	require.NoError(t, err)
	_, waitErr := got.Wait(t.Context(), scheduled.ID)
	snapshot, getErr := got.Get(scheduled.ID)

	// Assert
	require.NoError(t, waitErr)
	require.NoError(t, getErr)
	assert.Equal(t, model.ExecutionStateErrored, snapshot.State)
	assert.NotEmpty(t, snapshot.EventID)
}

// Outside a bubble: it stops the pool.
func TestServerGraphStopWaitsForCancelledExecutions(t *testing.T) {
	// Arrange
	started := make(chan struct{})
	var returned atomic.Bool
	runner := newMockBasedRunner(func(ctx context.Context, _ service.RunPlan) error {
		close(started)
		<-ctx.Done()
		time.Sleep(50 * time.Millisecond)
		returned.Store(true)
		return ctx.Err()
	})
	newStoppedAppPondPool := func(lc fx.Lifecycle) pond.Pool {
		p := pond.NewPool(0, pond.WithoutPanicRecovery())
		lc.Append(fx.StopHook(p.StopAndWait))
		return p
	}
	var executions service.ExecutionService
	app := fxtest.New(t,
		fx.Supply(fx.Annotate(runner, fx.As(new(service.Runner))), service.APIEventEncoder((&recorder{}).encode), config.Configuration{}, zap.NewNop()),
		fx.Provide(fx.Annotate(newStoppedAppPondPool, fx.ResultTags(`name:"appPondPool"`))),
		NewFxOption(),
		fx.Populate(&executions),
	)
	app.RequireStart()
	created, err := executions.Schedule(t.Context(), spec(t, "Release check"))
	require.NoError(t, err)
	<-started
	ended, cancel := context.WithCancel(t.Context())
	cancel()

	// Act
	_ = executions.Stop(ended)
	app.RequireStop()

	// Assert
	assert.True(t, returned.Load(), "the graph's stop returned before the cancelled run")
	got, err := executions.Get(created.ID)
	require.NoError(t, err)
	assert.Equal(t, model.ExecutionStateStopped, got.State)
}

// Outside a bubble: it stops the pool.
func TestNewFxOptionStopsTheExecutions(t *testing.T) {
	// Arrange
	var appPondPool pond.Pool
	newStoppedAppPondPool := func(lc fx.Lifecycle) pond.Pool {
		appPondPool = pond.NewPool(0, pond.WithoutPanicRecovery())
		lc.Append(fx.StopHook(appPondPool.StopAndWait))
		return appPondPool
	}
	var calls atomic.Int32
	var executions service.ExecutionService
	app := fxtest.New(t,
		fx.Supply(fx.Annotate(blockingRunner(&calls), fx.As(new(service.Runner))), service.APIEventEncoder((&recorder{}).encode), config.Configuration{}, zap.NewNop()),
		fx.Provide(fx.Annotate(newStoppedAppPondPool, fx.ResultTags(`name:"appPondPool"`))),
		NewFxOption(),
		fx.Populate(&executions),
	)
	app.RequireStart()
	created, err := executions.Schedule(t.Context(), spec(t, "Release check"))
	require.NoError(t, err)
	require.Eventually(t, func() bool { return calls.Load() == 1 }, 5*time.Second, time.Millisecond)
	stopCtx, cancel := context.WithTimeout(t.Context(), 10*time.Second)
	defer cancel()
	stopped := make(chan error, 1)

	// Act
	go func() { stopped <- app.Stop(stopCtx) }()

	// Assert
	select {
	case err := <-stopped:
		require.NoError(t, err)
	case <-time.After(5 * time.Second):
		require.FailNow(t, "the graph's stop waited for a run nobody cancelled")
	}
	got, err := executions.Get(created.ID)
	require.NoError(t, err)
	assert.Equal(t, model.ExecutionStateStopped, got.State)
	assert.True(t, appPondPool.Stopped())
}

// Outside a bubble: it stops the pool, which would wait forever for a sweep nobody ended.
func TestNewFxOptionWithAStore(t *testing.T) {
	// Arrange
	dir := t.TempDir()
	const id = "01JDZ8RUNNING0000000000000"
	seedRecord(t, dir, testProject, id, "Release check", model.ExecutionStateRunning, time.Time{})
	var appPondPool pond.Pool
	newStoppedAppPondPool := func(lc fx.Lifecycle) pond.Pool {
		appPondPool = pond.NewPool(0, pond.WithoutPanicRecovery())
		lc.Append(fx.StopHook(appPondPool.StopAndWait))
		return appPondPool
	}
	var executions service.ExecutionService
	app := fxtest.New(t,
		fx.Supply(fx.Annotate(refusingRunner(nil), fx.As(new(service.Runner))), service.APIEventEncoder((&recorder{}).encode),
			config.Configuration{Web: config.Web{ExecutionCache: testCache}}, zap.NewNop(), store.New(dir)),
		fx.Provide(fx.Annotate(newStoppedAppPondPool, fx.ResultTags(`name:"appPondPool"`))),
		NewFxOption(),
		fx.Populate(&executions),
	)
	stopCtx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
	defer cancel()

	// Act
	app.RequireStart()
	got, getErr := executions.Get(id)
	stopErr := app.Stop(stopCtx)

	// Assert
	require.NoError(t, getErr)
	assert.Equal(t, model.ExecutionStateErrored, got.State)
	require.NoError(t, stopErr)
	assert.True(t, appPondPool.Stopped())
}
