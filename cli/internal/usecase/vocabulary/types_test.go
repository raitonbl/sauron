package vocabulary

import (
	"maps"
	"slices"
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/delfimarime/hecate/cli/internal/app/config"
	"github.com/delfimarime/hecate/plugin-sdk/step/expression"
)

func TestBuiltinsAreEveryPlaceholder(t *testing.T) {
	// Arrange
	want := append(expression.Names(), "docstring", "table")

	// Act
	got := builtins()

	// Assert
	assert.ElementsMatch(t, want, slices.Collect(maps.Keys(got)))
	for name, b := range got {
		assert.NotEmpty(t, b.description, name)
		assert.NotEmpty(t, b.schema["type"], name)
	}
}

func TestCustomSchema(t *testing.T) {
	ptr := func(v float64) *float64 { return &v }
	length := func(v int) *int { return &v }
	tests := []struct {
		name string
		t    config.Type
		want map[string]any
	}{
		{name: "only its type", t: config.Type{Type: config.TypeBoolean}, want: map[string]any{"type": "boolean"}},
		{
			name: "every keyword of a string",
			t: config.Type{
				Type: config.TypeString, Enum: []any{"dev", "prod"}, Pattern: "^[a-z]+$", MinLength: length(1), MaxLength: length(8),
				Format: "hostname", Description: "An environment.", Examples: []any{"dev"},
			},
			want: map[string]any{
				"type": "string", "enum": []any{"dev", "prod"}, "pattern": "^[a-z]+$", "minLength": 1, "maxLength": 8,
				"format": "hostname", "description": "An environment.", "examples": []any{"dev"},
			},
		},
		{
			name: "every bound of a number",
			t:    config.Type{Type: config.TypeNumber, Minimum: ptr(0), Maximum: ptr(1), ExclusiveMinimum: ptr(-1), ExclusiveMaximum: ptr(2)},
			want: map[string]any{"type": "number", "minimum": 0.0, "maximum": 1.0, "exclusiveMinimum": -1.0, "exclusiveMaximum": 2.0},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Act
			got := customSchema(tt.t)

			// Assert
			assert.Equal(t, tt.want, got)
		})
	}
}
