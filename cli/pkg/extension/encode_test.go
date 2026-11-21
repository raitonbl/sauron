package extension

import (
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/delfimarime/hecate/cli/pkg/plugin"
)

func TestEncodeInput(t *testing.T) {
	at := time.Date(2026, 11, 21, 10, 0, 0, 0, time.UTC)
	tests := []struct {
		name    string
		in      Input
		want    Input
		wantErr bool
	}{
		{
			name: "values, configuration and the Git ref round-trip",
			in:   Input{Values: map[string]any{"tag": "1.0", "n": 3}, Configuration: map[string]any{"registry": "nexus"}, GitRef: &plugin.GitRef{Branch: "main", SHA: "abc", MergeRequest: 7, Event: plugin.EventPush, At: at}},
			want: Input{Values: map[string]any{"tag": "1.0", "n": float64(3)}, Configuration: map[string]any{"registry": "nexus"}, GitRef: &plugin.GitRef{Branch: "main", SHA: "abc", MergeRequest: 7, Event: plugin.EventPush, At: at}},
		},
		{
			name: "nothing yet",
			in:   Input{GitRef: &plugin.GitRef{Branch: "main"}},
			want: Input{Values: map[string]any{}, Configuration: map[string]any{}, GitRef: &plugin.GitRef{Branch: "main"}},
		},
		{name: "values that are not JSON", in: Input{Values: map[string]any{"ch": make(chan int)}}, wantErr: true},
		{name: "configuration that is not JSON", in: Input{Configuration: map[string]any{"ch": make(chan int)}}, wantErr: true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Arrange
			in := tt.in

			// Act
			got, err := EncodeInput(in)

			// Assert
			if tt.wantErr {
				require.Error(t, err)
				return
			}
			require.NoError(t, err)
			assert.Equal(t, tt.want, DecodeInput(got))
		})
	}
}
