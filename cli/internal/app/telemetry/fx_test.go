package telemetry

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.uber.org/fx"
	"go.uber.org/zap"
)

func TestNewFxOptions(t *testing.T) {
	tests := []struct {
		name    string
		level   string
		wantErr string
	}{
		{name: "provides the logger", level: "error"},
		{name: "fails the graph on a bad level", level: "loud", wantErr: "telemetry: log level"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Arrange
			var logger *zap.Logger
			app := fx.New(fx.Supply(build, newConfiguration(tt.level)), NewFxOptions(), fx.Populate(&logger))

			// Act
			err := app.Err()

			// Assert
			if tt.wantErr != "" {
				assert.ErrorContains(t, err, tt.wantErr)
				return
			}
			require.NoError(t, err)
			assert.NotNil(t, logger)
		})
	}
}
