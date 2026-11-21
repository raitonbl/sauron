package config

import (
	"testing"

	"github.com/spf13/afero"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.uber.org/fx"
)

func TestNewFxOptions(t *testing.T) {
	tests := []struct {
		name      string
		sources   []fx.Option
		wantLevel string
		wantErr   string
	}{
		{name: "loads the configuration from the sources", sources: []fx.Option{WithSources(WithFile(file), WithOverrides("log.level=debug"))}, wantLevel: "debug"},
		{name: "loads the defaults without sources", wantLevel: "info"},
		{name: "always loads the configuration, so a bad source fails the graph", sources: []fx.Option{WithSources(WithOverrides("no-equals"))}, wantErr: `config: override "no-equals" is not key=value`},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Arrange
			var cfg Configuration
			app := fx.New(
				fx.NopLogger,
				fx.Supply(BuildInfo{Name: "hecate"}, fx.Annotate(newFs(t), fx.As(new(afero.Fs)))),
				NewFxOptions(),
				fx.Options(tt.sources...),
				fx.Populate(&cfg),
			)

			// Act
			err := app.Err()

			// Assert
			if tt.wantErr != "" {
				assert.ErrorContains(t, err, tt.wantErr)
				return
			}
			require.NoError(t, err)
			assert.Equal(t, tt.wantLevel, cfg.Log.Level)
		})
	}
}
