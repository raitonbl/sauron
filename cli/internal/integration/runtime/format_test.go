package runtime

import (
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/delfimarime/sauron/plugin-sdk/step"
)

func TestFormatConvertsBack(t *testing.T) {
	tests := []struct {
		placeholder string
		value       any
		want        string
	}{
		{placeholder: "string", value: "x", want: "x"},
		{placeholder: "int", value: int64(-4), want: "-4"},
		{placeholder: "float", value: 1.5, want: "1.5"},
		{placeholder: "bool", value: true, want: "true"},
		{placeholder: "duration", value: 90 * time.Second, want: "1m30s"},
		{placeholder: "timestamp", value: time.Date(2026, 11, 22, 10, 0, 0, 0, time.UTC), want: "2026-11-22T10:00:00Z"},
		{placeholder: "date", value: step.Date{Year: 2026, Month: time.November, Day: 22}, want: "2026-11-22"},
		{placeholder: "size", value: step.Size(1500), want: "1500B"},
		{placeholder: "[]int", value: []int64{80, 443}, want: "80, 443"},
	}
	for _, tt := range tests {
		t.Run(tt.placeholder, func(t *testing.T) {
			// Arrange
			d := single(t, "{"+tt.placeholder+"}")

			// Act
			got, err := format(tt.value)

			// Assert
			require.NoError(t, err)
			assert.Equal(t, tt.want, got)
			back, err := d.value(0, got, nil)
			require.NoError(t, err)
			assert.Equal(t, tt.value, back)
		})
	}
}

func TestFormatRefuses(t *testing.T) {
	_, err := format(step.Table{})
	assert.ErrorContains(t, err, "is not a placeholder's value")
}
