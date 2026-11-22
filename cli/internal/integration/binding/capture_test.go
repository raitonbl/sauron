package binding

import (
	"reflect"
	"regexp"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/delfimarime/hecate/plugin-sdk/step"
	"github.com/delfimarime/hecate/plugin-sdk/step/expression"
)

// parameter is the single parameter of the declaration `{name}`.
func parameter(t *testing.T, name string) (capture, expression.Parameter) {
	t.Helper()
	d, err := Parse("{" + name + "}")
	require.NoError(t, err)
	return d.captures[0], d.Parameters[0]
}

func mustGlob(t *testing.T, s string) step.Glob {
	t.Helper()
	g, err := step.ParseGlob(s)
	require.NoError(t, err)
	return g
}

// samples are a valid text of every parameter type.
var samples = map[string]string{
	"string": "x", "regexp": `a\d`, "glob": "a*", "url": "https://x.local", "status": "OK",
	"int": "1", "float": "0.5", "bool": "true", "duration": "1m", "date": "2026-11-22",
	"timestamp": "2026-11-22T10:00:00Z", "size": "1KB", "[]string": `"a", "b"`, "[]int": "1, 2",
	"[]float": "0.5, 1", "[]bool": "true, false", "enum": "A",
}

func TestCapturesDeliverEachGoType(t *testing.T) {
	for _, name := range expression.Names() {
		t.Run(name, func(t *testing.T) {
			// Arrange
			c, ok := captures[name]
			require.True(t, ok, "{%s} has no capture", name)
			sample, ok := samples[name]
			require.True(t, ok, "{%s} has no sample", name)
			p := expression.Parameter{Name: name, Type: name, Choices: []string{"A"}}
			want, _ := expression.GoType(name)

			// Act
			got, err := c.value(p, sample, nil)

			// Assert
			require.NoError(t, err)
			assert.Equal(t, want, reflect.TypeOf(got))
			assert.Regexp(t, "^"+c.pattern(p)+"$", quote(name, sample))
		})
	}
}

// quote is sample as a step writes it: quoted when its parameter type is.
func quote(name, sample string) string {
	if captures[name].fill == fillQuoted {
		return `"` + sample + `"`
	}
	return sample
}

func TestCaptureValue(t *testing.T) {
	tests := []struct {
		placeholder string
		text        string
		want        any
		wantErr     string
	}{
		{placeholder: "string", text: `say \"hi\"`, want: `say "hi"`},
		{placeholder: "regexp", text: `ok\s+\d+`, want: regexp.MustCompile(`ok\s+\d+`)},
		{placeholder: "regexp", text: `(unclosed`, wantErr: `{regexp} "(unclosed"`},
		{placeholder: "glob", text: "release/*", want: mustGlob(t, "release/*")},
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
		{placeholder: "date", text: "2026-11-22", want: step.Date{Year: 2026, Month: time.November, Day: 22}},
		{placeholder: "date", text: "2026-13-01", wantErr: "month out of range"},
		{placeholder: "timestamp", text: "2026-11-22T10:00:00Z", want: time.Date(2026, 11, 22, 10, 0, 0, 0, time.UTC)},
		{placeholder: "size", text: "1.5GB", want: step.Size(1_500_000_000)},
		{placeholder: "size", text: "2KiB", want: step.Size(2048)},
		{placeholder: "size", text: "10B", want: step.Size(10)},
		{placeholder: "[]string", text: `"api", "web \"x\""`, want: []string{"api", `web "x"`}},
		{placeholder: "[]int", text: "80, 443", want: []int64{80, 443}},
		{placeholder: "[]float", text: "0.5,1", want: []float64{0.5, 1}},
		{placeholder: "[]bool", text: "true , false", want: []bool{true, false}},
	}
	for _, tt := range tests {
		t.Run(tt.placeholder+" "+tt.text, func(t *testing.T) {
			// Arrange
			c, p := parameter(t, tt.placeholder)

			// Act
			got, err := c.value(p, tt.text, nil)

			// Assert
			if tt.wantErr != "" {
				assert.ErrorContains(t, err, tt.wantErr)
				return
			}
			require.NoError(t, err)
			assert.Equal(t, tt.want, got)
			assert.Equal(t, p.GoType(), reflect.TypeOf(got))
		})
	}
}

func TestCaptureValueFills(t *testing.T) {
	fill := func(s string) (string, error) {
		return strings.NewReplacer("{{ .n }}", "42", "{{ .d }}", "90s", "{{ .s }}", `a"b`, "{{ .l }}", "1, 2", "{{ .bad }}", "x", "{{ .c }}", "[").Replace(s), nil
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
		{placeholder: "glob", text: "v{{ .n }}/*", want: mustGlob(t, "v42/*")},
		{placeholder: "glob", text: "v{{ .c }}", wantErr: `{glob} "v{{ .c }}": step: unsupported glob`},
		{placeholder: "regexp", text: `{{ .n }}\d`, want: regexp.MustCompile(`42\d`)},
	}
	for _, tt := range tests {
		t.Run(tt.placeholder+" "+tt.text, func(t *testing.T) {
			// Arrange
			c, p := parameter(t, tt.placeholder)

			// Act
			got, err := c.value(p, tt.text, fill)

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
