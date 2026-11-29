package app

import (
	"runtime"
	"testing"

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
	return fxtest.New(t, newFxOptions(build, cfg, config.NewSecretMask(cfg), opts...), fx.Populate(got))
}

func TestPoolTree(t *testing.T) {
	tests := []struct {
		name string
		pool func(got pools) pond.Pool
		want int
	}{
		{name: "global is unbounded", pool: func(got pools) pond.Pool { return got.Global }, want: pond.Unbounded},
		{name: "scenarios run one per CPU", pool: func(got pools) pond.Pool { return got.Scenarios }, want: runtime.GOMAXPROCS(0)},
		{name: "plugins start one per CPU", pool: func(got pools) pond.Pool { return got.Plugins }, want: runtime.GOMAXPROCS(0)},
		{name: "suites are unbounded", pool: func(got pools) pond.Pool { return got.Suites }, want: pond.Unbounded},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Arrange
			var got pools
			app := newPoolGraph(t, config.Configuration{Concurrency: 1}, &got)

			// Act
			app.RequireStart()
			pool := tt.pool(got)
			size := pool.MaxConcurrency()
			app.RequireStop()

			// Assert
			require.NotNil(t, pool)
			assert.Equal(t, tt.want, size)
			assert.True(t, pool.Stopped(), "global's stop stops the tree")
		})
	}
}

func TestSubpoolsShareGlobal(t *testing.T) {
	// Arrange
	var got pools
	app := newPoolGraph(t, config.Configuration{Concurrency: 1}, &got)
	app.RequireStart()
	defer app.RequireStop()

	// Act
	err := got.Scenarios.Submit(func() {}).Wait()

	// Assert
	require.NoError(t, err)
	assert.EqualValues(t, 1, got.Global.CompletedTasks(), "a subpool's task runs on a worker of global")
	assert.NotSame(t, got.Scenarios, got.Plugins)
}
