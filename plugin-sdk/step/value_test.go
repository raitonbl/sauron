package step

import (
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestValue(t *testing.T) {
	type name string
	tests := []struct {
		name    string
		value   any
		want    any
		wantErr string
	}{
		{name: "a string", value: "x", want: "x"},
		{name: "an int becomes an int64", value: 3, want: int64(3)},
		{name: "a named string becomes a string", value: name("x"), want: "x"},
		{name: "a float32 becomes a float64", value: float32(0.5), want: 0.5},
		{name: "a duration stays one", value: time.Minute, want: time.Minute},
		{name: "a size stays one", value: Size(10), want: Size(10)},
		{name: "a list of ints", value: []int{1, 2}, want: []int64{1, 2}},
		{name: "a decoded list", value: []any{int64(1), int64(2)}, want: []int64{1, 2}},
		{name: "a table is not a value", value: Table{}, wantErr: "is not a placeholder's value"},
		{name: "a map is not a value", value: map[string]any{}, wantErr: "is not a placeholder's value"},
		{name: "nothing", value: nil, wantErr: "no value"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Act
			got, err := Value(tt.value)

			// Assert
			if tt.wantErr != "" {
				assert.ErrorContains(t, err, tt.wantErr)
				return
			}
			require.NoError(t, err)
			assert.Equal(t, tt.want, got)
		})
	}
}
