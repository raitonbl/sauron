package notation

import (
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestTypeConvert(t *testing.T) {
	tests := []struct {
		placeholder string
		text        string
		want        any
		wantErr     string
	}{
		{placeholder: "string", text: `say \"hi\"`, want: `say "hi"`},
		{placeholder: "regexp", text: `ok\s+\d+`, want: `ok\s+\d+`},
		{placeholder: "regexp", text: `(unclosed`, wantErr: `{regexp} "(unclosed"`},
		{placeholder: "glob", text: "release/*", want: "release/*"},
		{placeholder: "glob", text: "release/[ab]", wantErr: "only * and ? are supported"},
		{placeholder: "url", text: "https://registry.local/v2/", want: "https://registry.local/v2/"},
		{placeholder: "url", text: "file://", wantErr: "not an absolute URL"},
		{placeholder: "url", text: "registry.local", wantErr: "not an absolute URL"},
		{placeholder: "status", text: "SUCCEEDED", want: "SUCCEEDED"},
		{placeholder: "enum:AUTO,MANUAL", text: "AUTO", want: "AUTO"},
		{placeholder: "int", text: "-42", want: int64(-42)},
		{placeholder: "int", text: "99999999999999999999", wantErr: "value out of range"},
		{placeholder: "float", text: "0.5", want: 0.5},
		{placeholder: "bool", text: "false", want: false},
		{placeholder: "duration", text: "1h30m", want: 90 * time.Minute},
		{placeholder: "date", text: "2026-11-22", want: Date{Year: 2026, Month: time.November, Day: 22}},
		{placeholder: "date", text: "2026-13-01", wantErr: "month out of range"},
		{placeholder: "timestamp", text: "2026-11-22T10:00:00Z", want: time.Date(2026, 11, 22, 10, 0, 0, 0, time.UTC)},
		{placeholder: "size", text: "1.5GB", want: Size(1_500_000_000)},
		{placeholder: "size", text: "2KiB", want: Size(2048)},
		{placeholder: "size", text: "10B", want: Size(10)},
		{placeholder: "[]string", text: `"api", "web \"x\""`, want: []string{"api", `web "x"`}},
		{placeholder: "[]int", text: "80, 443", want: []int64{80, 443}},
		{placeholder: "[]float", text: "0.5,1", want: []float64{0.5, 1}},
		{placeholder: "[]bool", text: "true , false", want: []bool{true, false}},
	}
	for _, tt := range tests {
		t.Run(tt.placeholder+" "+tt.text, func(t *testing.T) {
			// Arrange
			typ, err := typeOf(tt.placeholder)
			require.NoError(t, err)

			// Act
			got, err := typ.Convert(tt.text)

			// Assert
			if tt.wantErr != "" {
				assert.ErrorContains(t, err, tt.wantErr)
				return
			}
			require.NoError(t, err)
			assert.Equal(t, tt.want, got)
			assert.Equal(t, typ.GoType(), reflect.TypeOf(got))
		})
	}
}

func TestTypeConvertFills(t *testing.T) {
	fill := func(s string) (string, error) {
		return strings.NewReplacer("{{ .n }}", "42", "{{ .d }}", "90s", "{{ .s }}", `a"b`, "{{ .l }}", "1, 2", "{{ .bad }}", "x").Replace(s), nil
	}
	tests := []struct {
		placeholder string
		text        string
		want        any
		wantErr     string
	}{
		{placeholder: "int", text: "{{ .n }}", want: int64(42)},
		{placeholder: "int", text: "{{ .bad }}", wantErr: `{int} "{{ .bad }}"`},
		{placeholder: "duration", text: "{{ .d }}", want: 90 * time.Second},
		{placeholder: "[]int", text: "{{ .l }}", want: []int64{1, 2}},
		{placeholder: "string", text: `{{ .s }} \"q\"`, want: `a"b "q"`},
		{placeholder: "[]string", text: `"{{ .n }}", "x"`, want: []string{"42", "x"}},
		{placeholder: "status", text: "{{ .n }}", want: "{{ .n }}"},
	}
	for _, tt := range tests {
		t.Run(tt.placeholder+" "+tt.text, func(t *testing.T) {
			// Arrange
			typ, err := typeOf(tt.placeholder)
			require.NoError(t, err)

			// Act
			got, err := typ.convertFilled(tt.text, fill)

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

func TestDateString(t *testing.T) {
	assert.Equal(t, "2026-01-02", Date{Year: 2026, Month: time.January, Day: 2}.String())
}
