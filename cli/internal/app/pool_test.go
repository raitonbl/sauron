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
	tests := []struct {
		name        string
		concurrency int
		want        int
	}{
		{name: "one task per CPU at 0", concurrency: 0, want: runtime.GOMAXPROCS(0)},
		{name: "one task per CPU below 0", concurrency: -1, want: runtime.GOMAXPROCS(0)},
		{name: "one task at a time", concurrency: 1, want: 1},
		{name: "as many tasks at once as the configuration says", concurrency: 4, want: 4},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Arrange
			var p pond.Pool
			app := fxtest.New(t,
				fx.Supply(config.Configuration{Execution: config.Execution{Concurrency: tt.concurrency}}),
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
