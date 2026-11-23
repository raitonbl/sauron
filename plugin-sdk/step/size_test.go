package step

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestParseSize(t *testing.T) {
	tests := []struct {
		name    string
		text    string
		want    Size
		wantErr string
	}{
		{name: "bytes", text: "512B", want: 512},
		{name: "a decimal unit", text: "2KB", want: 2000},
		{name: "a binary unit", text: "512MiB", want: 512 << 20},
		{name: "a fraction", text: "1.5KiB", want: 1536},
		{name: "megabytes", text: "3MB", want: 3e6},
		{name: "gigabytes", text: "1GB", want: 1e9},
		{name: "terabytes", text: "1TB", want: 1e12},
		{name: "gibibytes", text: "1GiB", want: 1 << 30},
		{name: "tebibytes", text: "2TiB", want: 2 << 40},
		{name: "zero", text: "0B", want: 0},
		{name: "no unit", text: "512", wantErr: `"512" is not a size`},
		{name: "an unknown unit", text: "5PB", wantErr: `"5PB" is not a size`},
		{name: "no number", text: "MiB", wantErr: `"MiB" is not a size`},
		{name: "a negative number", text: "-1KB", wantErr: `"-1KB" is not a size`},
		{name: "an exponent", text: "1e3B", wantErr: `"1e3B" is not a size`},
		{name: "a space before the unit", text: "1 KB", wantErr: `"1 KB" is not a size`},
		{name: "a lowercase unit", text: "1kb", wantErr: `"1kb" is not a size`},
		{name: "empty", text: "", wantErr: `"" is not a size`},
		{name: "too large", text: "99999999TiB", wantErr: `"99999999TiB" is too large`},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Act
			got, err := ParseSize(tt.text)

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
