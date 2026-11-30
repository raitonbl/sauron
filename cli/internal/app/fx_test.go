package app

import (
	"testing"

	"github.com/alitto/pond/v2"
	"github.com/stretchr/testify/assert"
	"go.uber.org/fx"
	"go.uber.org/fx/fxtest"

	"github.com/raitonbl/sauron/cli/internal/app/config"
	"github.com/raitonbl/sauron/cli/internal/app/telemetry"
)

var build = config.BuildInfo{Name: "sauron", Version: "0.0.1-SNAPSHOT"}

func TestWithPondPools(t *testing.T) {
	// Arrange
	appPondPool := pond.NewPool(0)
	t.Cleanup(appPondPool.StopAndWait)
	scenarioPondPool, pluginPondPool, suitePondPool := appPondPool.NewSubpool(1), appPondPool.NewSubpool(1), appPondPool.NewSubpool(0)
	var got pools
	app := newPoolGraph(t, config.Configuration{Concurrency: 1}, &got, fx.Options(), WithPondPools(appPondPool, scenarioPondPool, pluginPondPool, suitePondPool))

	// Act
	app.RequireStart()
	app.RequireStop()

	// Assert
	assert.Same(t, appPondPool, got.AppPondPool)
	assert.Same(t, scenarioPondPool, got.ScenarioPondPool)
	assert.Same(t, pluginPondPool, got.PluginPondPool)
	assert.Same(t, suitePondPool, got.SuitePondPool)
	assert.False(t, appPondPool.Stopped(), "a tree given to the graph outlives it")
	assert.NoError(t, scenarioPondPool.Go(func() {}))
}

func TestWithTracing(t *testing.T) {
	tests := []struct {
		name       string
		opts       []Option
		wantRouter bool
	}{
		{name: "without it, the graph has no trace file router"},
		{name: "with it, the graph has the trace file router", opts: []Option{WithTracing()}, wantRouter: true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Arrange
			var router *telemetry.TraceFileRouter
			probe := fx.Invoke(func(in struct {
				fx.In
				Router *telemetry.TraceFileRouter `optional:"true"`
			}) {
				router = in.Router
			})
			cfg := config.Configuration{Log: config.Log{Level: "error"}}
			app := fxtest.New(t, NewFxOption(build, cfg, tt.opts...), probe)

			// Act
			app.RequireStart()
			app.RequireStop()

			// Assert
			assert.Equal(t, tt.wantRouter, router != nil)
		})
	}
}
