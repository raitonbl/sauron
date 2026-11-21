package config

import (
	"testing"

	"github.com/stretchr/testify/assert"
)

func TestBuildInfoEnvPrefix(t *testing.T) {
	tests := []struct {
		name string
		app  string
		want string
	}{
		{name: "lower case name", app: "hecate", want: "HECATE"},
		{name: "dashes become underscores", app: "my-hecate", want: "MY_HECATE"},
		{name: "dots become underscores", app: "acme.hecate", want: "ACME_HECATE"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Arrange
			build := BuildInfo{Name: tt.app}

			// Act
			got := build.EnvPrefix()

			// Assert
			assert.Equal(t, tt.want, got)
		})
	}
}
