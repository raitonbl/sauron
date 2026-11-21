package config

import (
	"testing"

	"github.com/stretchr/testify/assert"
)

func TestConfigurationEngine(t *testing.T) {
	ci := Engine{Ref: RefRepository}
	tests := []struct {
		name   string
		cfg    Configuration
		want   Engine
		wantOK bool
	}{
		{name: "no engine selected", cfg: Configuration{Engines: map[string]Engine{"ci": ci}}},
		{name: "the selected engine", cfg: Configuration{Engines: map[string]Engine{"ci": ci}, EngineName: "ci"}, want: ci, wantOK: true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Arrange
			cfg := tt.cfg

			// Act
			got, ok := cfg.Engine()

			// Assert
			assert.Equal(t, tt.want, got)
			assert.Equal(t, tt.wantOK, ok)
		})
	}
}
