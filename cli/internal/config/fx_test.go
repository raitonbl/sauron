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
		opts      []Option
		wantLevel string
		wantErr   string
	}{
		{name: "provides the build and the configuration", opts: []Option{WithFile(file), WithOverrides("log.level=debug")}, wantLevel: "debug"},
		{name: "always loads the configuration, so a bad source fails the graph", opts: []Option{WithOverrides("no-equals")}, wantErr: `config: override "no-equals" is not key=value`},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Arrange
			var (
				build BuildInfo
				cfg   Configuration
			)
			app := fx.New(fx.NopLogger, fx.Supply(fx.Annotate(newFs(t), fx.As(new(afero.Fs)))), NewFxOptions(BuildInfo{Name: "hecate"}, tt.opts...), fx.Populate(&build, &cfg))

			// Act
			err := app.Err()

			// Assert
			if tt.wantErr != "" {
				assert.ErrorContains(t, err, tt.wantErr)
				return
			}
			require.NoError(t, err)
			assert.Equal(t, "hecate", build.Name)
			assert.Equal(t, tt.wantLevel, cfg.Log.Level)
		})
	}
}
