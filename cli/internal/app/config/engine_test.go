package config

import (
	"testing"

	"github.com/stretchr/testify/assert"
)

func TestEngineIsRepository(t *testing.T) {
	tests := []struct {
		name   string
		engine Engine
		want   bool
	}{
		{"the repository's CI", Engine{Ref: RefRepository}, true},
		{"a separate engine", Engine{Kind: KindArgoWorkflows}, false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Arrange
			e := tt.engine

			// Act
			got := e.IsRepository()

			// Assert
			assert.Equal(t, tt.want, got)
		})
	}
}
