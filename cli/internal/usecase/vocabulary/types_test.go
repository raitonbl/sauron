package vocabulary

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/delfimarime/hecate/cli/internal/app/config"
	"github.com/delfimarime/hecate/cli/internal/integration/runtime"
)

func TestTypesOf(t *testing.T) {
	// Arrange
	ts, err := runtime.NewTypes(map[string]config.Type{"environment": {Type: config.TypeString, Enum: []any{"dev"}, Description: "Where."}})
	require.NoError(t, err)

	// Act
	got := typesOf(ts)

	// Assert
	require.Len(t, got, len(ts.All()))
	for i, want := range ts.All() {
		assert.Equal(t, Type{Name: want.Name, Description: want.Description, Schema: want.Schema, Builtin: want.Builtin}, got[i])
	}
	assert.Contains(t, got, Type{Name: "environment", Description: "Where.", Schema: map[string]any{"type": "string", "enum": []any{"dev"}, "description": "Where."}})
	assert.Contains(t, got, Type{Name: "duration", Description: "A length of time, unquoted, in Go's notation, such as 90s or 1h30m.", Schema: map[string]any{"type": "string", "format": "duration"}, Builtin: true})
}
