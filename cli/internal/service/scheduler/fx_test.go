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

	"github.com/raitonbl/sauron/cli/internal/service"
)

func TestNewFxOption(t *testing.T) {
	// Arrange
	var got service.ExecutionService
	app := fxtest.New(t,
		fx.Provide(func() service.Runner { return refusing(nil) }),
		fx.Supply(service.EventEncoder((&recorder{}).encode)),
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
	assert.Equal(t, service.StateErrored, snapshot.State)
	assert.NotEmpty(t, snapshot.EventID)
}

// TestServerGraphStopWaitsForCancelledExecutions is the server's second signal: Stop on an ended ctx
// cancels the executions and returns at once, and the graph's stop waits for their runs to return.
// Outside a bubble: it stops the pool.
func TestServerGraphStopWaitsForCancelledExecutions(t *testing.T) {
	// Arrange
	started := make(chan struct{})
	var returned atomic.Bool
	runner := runFunc(func(ctx context.Context, _ service.RunPlan) error {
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
		fx.Supply(fx.Annotate(runner, fx.As(new(service.Runner))), service.EventEncoder((&recorder{}).encode)),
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
	assert.Equal(t, service.StateCancelled, got.State)
}

// TestNewFxOptionStopsTheExecutions stops the graph without calling Stop: the scheduler's hook cancels the run
// before the app pool waits for it. Outside a bubble: it stops the pool.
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
		fx.Supply(fx.Annotate(blocking(&calls), fx.As(new(service.Runner))), service.EventEncoder((&recorder{}).encode)),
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
	assert.Equal(t, service.StateCancelled, got.State)
	assert.True(t, appPondPool.Stopped())
}
