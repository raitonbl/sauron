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
	Pool pond.Pool
	Root pond.Pool `name:"root"`
}

func newPoolGraph(t *testing.T, cfg config.Configuration, got *pools, opts ...fx.Option) *fxtest.App {
	t.Helper()
	return fxtest.New(t, newFxOptions(build, cfg, config.NewSecretMask(cfg), opts...), fx.Populate(got))
}

func TestNewPool(t *testing.T) {
	tests := []struct {
		name string
		cfg  config.Configuration
	}{
		{name: "one per CPU when the run takes one scenario at a time", cfg: config.Configuration{Concurrency: 1}},
		{name: "one per CPU when the run takes the machine's ceiling", cfg: config.Configuration{Concurrency: config.MaxConcurrency()}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Arrange
			var got pools
			app := newPoolGraph(t, tt.cfg, &got)

			// Act
			app.RequireStart()
			size := got.Pool.MaxConcurrency()
			app.RequireStop()

			// Assert
			require.NotNil(t, got.Pool)
			assert.Equal(t, runtime.GOMAXPROCS(0), size)
			assert.True(t, got.Pool.Stopped(), "the pool stops with the graph")
		})
	}
}

func TestRootPool(t *testing.T) {
	tests := []struct {
		name string
		opts []fx.Option
	}{
		{name: "the graph builds and stops a root of its own"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Arrange
			var got pools
			app := newPoolGraph(t, config.Configuration{Concurrency: 1}, &got, tt.opts...)

			// Act
			app.RequireStart()
			size := got.Root.MaxConcurrency()
			app.RequireStop()

			// Assert
			require.NotNil(t, got.Root)
			assert.Equal(t, runtime.GOMAXPROCS(0), size)
			assert.NotSame(t, got.Pool, got.Root)
			assert.True(t, got.Root.Stopped(), "the graph's own root stops with the graph")
		})
	}
}

func TestWithRootPool(t *testing.T) {
	// Arrange
	root := NewRootPool()
	t.Cleanup(root.StopAndWait)
	var got pools
	app := newPoolGraph(t, config.Configuration{Concurrency: 1}, &got, WithRootPool(root))

	// Act
	app.RequireStart()
	app.RequireStop()

	// Assert
	assert.Same(t, root, got.Root)
	assert.NotSame(t, got.Pool, got.Root)
	assert.False(t, root.Stopped(), "a root given to the graph outlives it")
	assert.NoError(t, root.Go(func() {}))
}
