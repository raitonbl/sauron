package wire

import (
	"regexp"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/delfimarime/hecate/plugin-sdk/step"
)

func TestEncodeArgument(t *testing.T) {
	at := time.Date(2026, 11, 22, 10, 0, 0, 0, time.UTC)
	tests := []struct {
		name    string
		value   any
		want    any
		wantErr string
	}{
		{name: "text", value: "x:1.0", want: "x:1.0"},
		{name: "an int", value: 3, want: int64(3)},
		{name: "an int64", value: int64(-3), want: int64(-3)},
		{name: "a number", value: 0.5, want: 0.5},
		{name: "a boolean", value: true, want: true},
		{name: "a duration", value: 90 * time.Minute, want: 90 * time.Minute},
		{name: "a timestamp", value: at, want: at},
		{name: "a date", value: step.Date{Year: 2026, Month: time.November, Day: 22}, want: step.Date{Year: 2026, Month: time.November, Day: 22}},
		{name: "a size", value: step.Size(1500), want: step.Size(1500)},
		{name: "a list", value: []string{"api", "web"}, want: []any{"api", "web"}},
		{name: "a table", value: step.Table{Header: []string{"name", "value"}, Rows: [][]string{{"TARGET", "staging"}}}, want: step.Table{Header: []string{"name", "value"}, Rows: [][]string{{"TARGET", "staging"}}}},
		{name: "a doc string", value: step.DocString{Content: "1.0.0", MediaType: "text"}, want: step.DocString{Content: "1.0.0", MediaType: "text"}},
		{name: "a glob is its text", value: mustGlob(t, "release/*"), want: "release/*"},
		{name: "a regexp is its text", value: regexp.MustCompile(`ok\s+\d+`), want: `ok\s+\d+`},
		{name: "a list of globs", value: []step.Glob{mustGlob(t, "a*")}, want: []any{"a*"}},
		{name: "no placeholder's value", value: struct{}{}, wantErr: "a struct {} is not a placeholder's value"},
		{name: "a list of no placeholder's values", value: []chan int{make(chan int)}, wantErr: "a chan int is not a placeholder's value"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Act
			got, err := encodeArgument(tt.value)

			// Assert
			if tt.wantErr != "" {
				assert.ErrorContains(t, err, tt.wantErr)
				return
			}
			require.NoError(t, err)
			assert.Equal(t, tt.want, decodeArgument(got))
		})
	}
}

func mustGlob(t *testing.T, s string) step.Glob {
	t.Helper()
	g, err := step.ParseGlob(s)
	require.NoError(t, err)
	return g
}

func TestDecodeArgumentOfNothing(t *testing.T) {
	assert.Nil(t, decodeArgument(nil))
}
