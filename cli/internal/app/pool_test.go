package app

import (
	"runtime"
	"testing"

	"github.com/alitto/pond/v2"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.uber.org/fx"
	"go.uber.org/fx/fxtest"

	"github.com/delfimarime/sauron/cli/internal/app/config"
)

func TestNewPool(t *testing.T) {
	limit := func(n int) *int { return &n }
	execution := func(concurrency int) config.Execution { return config.Execution{Concurrency: concurrency} }
	tests := []struct {
		name string
		cfg  config.Configuration
		want int
	}{
		{name: "one task per CPU at 0", cfg: config.Configuration{Execution: execution(0)}, want: runtime.GOMAXPROCS(0)},
		{name: "one task per CPU below 0", cfg: config.Configuration{Execution: execution(-1)}, want: runtime.GOMAXPROCS(0)},
		{name: "one task at a time", cfg: config.Configuration{Execution: execution(1)}, want: 1},
		{name: "as many tasks at once as the configuration says", cfg: config.Configuration{Execution: execution(4)}, want: 4},
		{
			name: "the selected engine's lower limit wins",
			cfg:  config.Configuration{Execution: execution(4), EngineName: "argo", Engines: map[string]config.Engine{"argo": {Concurrency: limit(2)}}},
			want: 2,
		},
		{
			name: "the selected engine's higher limit adds nothing",
			cfg:  config.Configuration{Execution: execution(2), EngineName: "argo", Engines: map[string]config.Engine{"argo": {Concurrency: limit(8)}}},
			want: 2,
		},
		{
			name: "the selected engine's limit lowers one task per CPU",
			cfg:  config.Configuration{Execution: execution(0), EngineName: "argo", Engines: map[string]config.Engine{"argo": {Concurrency: limit(1)}}},
			want: 1,
		},
		{
			name: "an engine without a limit adds none",
			cfg:  config.Configuration{Execution: execution(4), EngineName: "argo", Engines: map[string]config.Engine{"argo": {}}},
			want: 4,
		},
		{
			name: "an engine that is not selected adds no limit",
			cfg:  config.Configuration{Execution: execution(4), Engines: map[string]config.Engine{"argo": {Concurrency: limit(1)}}},
			want: 4,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Arrange
			var p pond.Pool
			app := fxtest.New(t,
				fx.Supply(tt.cfg),
				fx.Provide(newPool),
				fx.Populate(&p),
			)

			// Act
			app.RequireStart()
			size := p.MaxConcurrency()
			app.RequireStop()

			// Assert
			require.NotNil(t, p)
			assert.Equal(t, tt.want, size)
			assert.True(t, p.Stopped(), "the pool stops with the application")
		})
	}
}
