package config

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestSizeUnmarshalText(t *testing.T) {
	tests := []struct {
		name    string
		text    string
		want    Size
		wantErr string
	}{
		{name: "bytes", text: "10B", want: 10},
		{name: "zero", text: "0B", want: 0},
		{name: "a binary unit", text: "1GiB", want: 1 << 30},
		{name: "a decimal unit", text: "2MB", want: 2_000_000},
		{name: "a fraction", text: "1.5KB", want: 1500},
		{name: "a fraction of a binary unit", text: "0.5KiB", want: 512},
		{name: "no unit", text: "10", wantErr: `"10" is not a size`},
		{name: "an unknown unit", text: "10PB", wantErr: `"10PB" is not a size`},
		{name: "no number", text: "GiB", wantErr: `"GiB" is not a size`},
		{name: "a negative size", text: "-1GiB", wantErr: `"-1GiB" is not a size`},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Arrange
			var got Size

			// Act
			err := got.UnmarshalText([]byte(tt.text))

			// Assert
			if tt.wantErr != "" {
				assert.EqualError(t, err, tt.wantErr)
				return
			}
			require.NoError(t, err)
			assert.Equal(t, tt.want, got)
		})
	}
}
