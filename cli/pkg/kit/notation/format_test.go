package notation

import (
	"reflect"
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

func TestFormat(t *testing.T) {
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
		{placeholder: "date", value: Date{Year: 2026, Month: time.November, Day: 22}, want: "2026-11-22"},
		{placeholder: "size", value: Size(1500), want: "1500B"},
		{placeholder: "[]int", value: []int64{80, 443}, want: "80, 443"},
	}
	for _, tt := range tests {
		t.Run(tt.placeholder, func(t *testing.T) {
			// Arrange
			typ, err := typeOf(tt.placeholder)
			require.NoError(t, err)

			// Act
			got, err := Format(tt.value)

			// Assert
			require.NoError(t, err)
			assert.Equal(t, tt.want, got)
			back, err := typ.Convert(got)
			require.NoError(t, err)
			assert.True(t, reflect.DeepEqual(tt.value, back), "%v converts back to %v", got, back)
		})
	}
}
