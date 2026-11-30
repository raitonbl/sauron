package app

import (
	"io"
	"os"
	"runtime"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/alitto/pond/v2"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.uber.org/fx"
	"go.uber.org/fx/fxtest"

	"github.com/raitonbl/sauron/cli/internal/app/config"
)

type pools struct {
	fx.In
	Global    pond.Pool `name:"global"`
	Scenarios pond.Pool `name:"scenarios"`
	Plugins   pond.Pool `name:"plugins"`
	Suites    pond.Pool `name:"suites"`
}

func newPoolGraph(t *testing.T, cfg config.Configuration, got *pools, opts ...fx.Option) *fxtest.App {
	t.Helper()
	return fxtest.New(t, newFxOption(build, cfg, config.NewSecretMask(cfg), opts...), fx.Populate(got))
}

func TestGlobalPool(t *testing.T) {
	submitterRelease := make(chan struct{})
	tests := []struct {
		name string
		opts []fx.Option
		act  func(t *testing.T, app *fxtest.App, p pond.Pool)
	}{
		{
			name: "every task starts at once, beyond one per CPU",
			act: func(t *testing.T, app *fxtest.App, p pond.Pool) {
				n := runtime.GOMAXPROCS(0) + 2
				var running atomic.Int32
				release := make(chan struct{})
				for range n {
					require.NoError(t, p.Go(func() { running.Add(1); <-release }))
				}
				require.Eventually(t, func() bool { return int(running.Load()) == n }, time.Second, time.Millisecond)
				close(release)
				app.RequireStop()
			},
		},
		{
			name: "the graph's stop waits for a running task",
			act: func(t *testing.T, app *fxtest.App, p pond.Pool) {
				release := make(chan struct{})
				require.NoError(t, p.Go(func() { <-release }))
				stopped := stopInBackground(app)
				assert.Never(t, isClosed(stopped), 50*time.Millisecond, 5*time.Millisecond)
				close(release)
				<-stopped
			},
		},
		{
			name: "a stopped pool refuses a task",
			act: func(t *testing.T, app *fxtest.App, p pond.Pool) {
				app.RequireStop()
				assert.ErrorIs(t, p.Go(func() {}), pond.ErrPoolStopped)
			},
		},
		{
			name: "a submitter's stop hook runs before the pool waits",
			opts: []fx.Option{fx.Invoke(fx.Annotate(func(lc fx.Lifecycle, p pond.Pool) error {
				lc.Append(fx.StopHook(func() { close(submitterRelease) }))
				return p.Go(func() { <-submitterRelease })
			}, fx.ParamTags(``, `name:"global"`)))},
			act: func(_ *testing.T, app *fxtest.App, _ pond.Pool) { app.RequireStop() },
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Arrange
			var got pools
			app := newPoolGraph(t, config.Configuration{Concurrency: 1}, &got, tt.opts...)
			app.RequireStart()

			// Act and assert
			tt.act(t, app, got.Global)
		})
	}
}

// TestGlobalPoolLeavesAPanicToCrash runs itself again, since the crash cannot be observed in its own process.
func TestGlobalPoolLeavesAPanicToCrash(t *testing.T) {
	const env = "GLOBAL_POOL_PANIC"
	if os.Getenv(env) == "1" {
		var got pools
		app := newPoolGraph(t, config.Configuration{Concurrency: 1}, &got)
		app.RequireStart()
		require.NoError(t, got.Global.Go(func() { panic("boom") }))
		time.Sleep(time.Second)
		return
	}
	// Arrange
	r, w, err := os.Pipe()
	require.NoError(t, err)
	t.Cleanup(func() { _ = r.Close() })
	child, err := os.StartProcess(os.Args[0], []string{os.Args[0], "-test.run=^TestGlobalPoolLeavesAPanicToCrash$"}, &os.ProcAttr{
		Env: append(os.Environ(), env+"=1"), Files: []*os.File{nil, w, w},
	})
	require.NoError(t, w.Close())
	require.NoError(t, err)
	t.Cleanup(func() { _ = child.Kill() })

	// Act
	output, readErr := io.ReadAll(r)
	state, err := child.Wait()

	// Assert
	require.NoError(t, readErr)
	require.NoError(t, err)
	assert.NotZero(t, state.ExitCode(), string(output))
	assert.Contains(t, string(output), "panic: boom")
}

func TestPoolTree(t *testing.T) {
	tests := []struct {
		name string
		tree func(t *testing.T) fx.Option
		act  func(t *testing.T, app *fxtest.App, got pools)
	}{
		{
			name: "sizes",
			tree: graphTree,
			act: func(t *testing.T, app *fxtest.App, got pools) {
				defer app.RequireStop()
				assert.Equal(t, pond.Unbounded, got.Global.MaxConcurrency())
				assert.Equal(t, pond.Unbounded, got.Suites.MaxConcurrency())
				assert.Equal(t, config.MaxConcurrency(), got.Scenarios.MaxConcurrency())
				assert.Equal(t, config.MaxConcurrency(), got.Plugins.MaxConcurrency())
				all := []pond.Pool{got.Global, got.Scenarios, got.Plugins, got.Suites}
				for i := range all {
					for j := i + 1; j < len(all); j++ {
						assert.NotSame(t, all[i], all[j])
					}
				}
			},
		},
		{
			name: "a waiter on global never blocks on saturated scenarios",
			tree: treeOfOneScenario,
			act: func(t *testing.T, app *fxtest.App, got pools) {
				defer app.RequireStop()
				release := saturate(t, got.Scenarios)
				started, done := make(chan struct{}), make(chan struct{})
				var ran atomic.Bool
				require.NoError(t, got.Global.Go(func() {
					close(started)
					slots := got.Scenarios.NewSubpool(1)
					_ = slots.Submit(func() { ran.Store(true) }).Wait()
					close(done)
				}))
				requireWithin(t, started)
				assert.False(t, ran.Load(), "the slot waits for scenarios")
				close(release)
				requireWithin(t, done)
				assert.True(t, ran.Load(), "the slot ran, not refused")
			},
		},
		{
			name: "a plugin starts while scenarios are saturated",
			tree: treeOfOneScenario,
			act: func(t *testing.T, app *fxtest.App, got pools) {
				defer app.RequireStop()
				release := saturate(t, got.Scenarios)
				defer close(release)
				requireWithin(t, waited(t, got.Plugins.NewGroup().Submit(func() {}).Wait))
			},
		},
		{
			name: "a suite starts while scenarios are saturated",
			tree: treeOfOneScenario,
			act: func(t *testing.T, app *fxtest.App, got pools) {
				defer app.RequireStop()
				release := saturate(t, got.Scenarios)
				defer close(release)
				n := runtime.GOMAXPROCS(0) + 2
				var together sync.WaitGroup
				together.Add(n)
				group := got.Suites.NewGroup()
				for range n {
					group.SubmitErr(func() error { together.Done(); together.Wait(); return nil })
				}
				requireWithin(t, waited(t, group.Wait))
			},
		},
		{
			name: "the graph's stop waits for a subpool's task and stops the tree",
			tree: graphTree,
			act: func(t *testing.T, app *fxtest.App, got pools) {
				release := make(chan struct{})
				require.NoError(t, got.Scenarios.Go(func() { <-release }))
				stopped := stopInBackground(app)
				assert.Never(t, isClosed(stopped), 50*time.Millisecond, 5*time.Millisecond)
				close(release)
				requireWithin(t, stopped)
				for _, p := range []pond.Pool{got.Global, got.Scenarios, got.Plugins, got.Suites} {
					assert.True(t, p.Stopped())
				}
				assert.ErrorIs(t, got.Scenarios.Go(func() {}), pond.ErrPoolStopped)
			},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Arrange
			var got pools
			app := newPoolGraph(t, config.Configuration{Concurrency: 1}, &got, tt.tree(t))
			app.RequireStart()

			// Act and assert
			tt.act(t, app, got)
		})
	}
}

func graphTree(*testing.T) fx.Option { return fx.Options() }

// treeOfOneScenario is the graph's tree with one scenario and one plugin at a time, stopped by the test.
func treeOfOneScenario(t *testing.T) fx.Option {
	global := pond.NewPool(0, pond.WithoutPanicRecovery())
	t.Cleanup(global.StopAndWait)
	return WithGlobalPool(global, global.NewSubpool(1), global.NewSubpool(1), global.NewSubpool(0))
}

// saturate holds every worker of p until the channel it returns is closed.
func saturate(t *testing.T, p pond.Pool) chan struct{} {
	t.Helper()
	release := make(chan struct{})
	for range p.MaxConcurrency() {
		require.NoError(t, p.Go(func() { <-release }))
	}
	return release
}

func stopInBackground(app *fxtest.App) chan struct{} {
	stopped := make(chan struct{})
	go func() {
		defer close(stopped)
		app.RequireStop()
	}()
	return stopped
}

func waited(t *testing.T, wait func() error) chan struct{} {
	done := make(chan struct{})
	go func() {
		defer close(done)
		assert.NoError(t, wait())
	}()
	return done
}

func isClosed(ch chan struct{}) func() bool {
	return func() bool {
		select {
		case <-ch:
			return true
		default:
			return false
		}
	}
}

func requireWithin(t *testing.T, ch chan struct{}) {
	t.Helper()
	require.Eventually(t, isClosed(ch), time.Second, time.Millisecond)
}
