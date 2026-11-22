package runtime

import (
	"errors"
	"reflect"
	"regexp"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/delfimarime/sauron/cli/internal/app/config"
	"github.com/delfimarime/sauron/plugin-sdk/step"
	"github.com/delfimarime/sauron/plugin-sdk/step/expression"
)

// builtinTypes are the built-in types alone.
func builtinTypes(t *testing.T) Types {
	t.Helper()
	types, err := NewTypes(nil)
	require.NoError(t, err)
	return types
}

// declare is text's Declaration against types.
func declare(t *testing.T, text string, types Types) Declaration {
	t.Helper()
	d, err := Declare(expression.MustParse(text), types)
	require.NoError(t, err)
	return d
}

// parameter is the type and the single parameter of the declaration `{name}`.
func parameter(t *testing.T, name string) (ParameterType, expression.Parameter) {
	t.Helper()
	d := declare(t, "{"+name+"}", builtinTypes(t))
	return d.types[0], d.Parameters[0]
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

func TestNewTypesHasEveryBuiltin(t *testing.T) {
	types := builtinTypes(t)
	for _, name := range expression.Names() {
		t.Run(name, func(t *testing.T) {
			// Arrange
			pt, ok := types.byName[name]
			require.True(t, ok, "{%s} has no ParameterType", name)
			sample, ok := samples[name]
			require.True(t, ok, "{%s} has no sample", name)
			p := expression.Parameter{Name: name, Type: name, Choices: []string{"A"}}
			want, _ := expression.GoType(name)

			// Act
			got, err := pt.value(p, sample, nil)

			// Assert
			require.NoError(t, err)
			assert.True(t, pt.Builtin)
			assert.NotEmpty(t, pt.Description)
			assert.NotEmpty(t, pt.Schema)
			assert.Equal(t, want, reflect.TypeOf(got))
			assert.Regexp(t, "^"+pt.pattern(p)+"$", quote(types, name, sample))
		})
	}
}

func TestNewTypesHasTheBlocks(t *testing.T) {
	types := builtinTypes(t)
	for _, name := range []string{"table", "docstring"} {
		t.Run(name, func(t *testing.T) {
			// Act
			pt, ok := types.byName[name]

			// Assert
			require.True(t, ok)
			assert.True(t, pt.Builtin)
			assert.NotEmpty(t, pt.Description)
			assert.NotEmpty(t, pt.Schema)
			assert.Nil(t, pt.pattern, "a block captures nothing")
		})
	}
}

// quote is sample as a step writes it: quoted when its parameter type is.
func quote(types Types, name, sample string) string {
	if types.byName[name].fill == fillQuoted {
		return `"` + sample + `"`
	}
	return sample
}

func ptr[T any](v T) *T { return &v }

func TestNewTypesCustom(t *testing.T) {
	tests := []struct {
		name       string
		typ        config.Type
		text       string
		want       any
		refused    string
		wantErr    string
		wantSchema map[string]any
	}{
		{
			name: "a string, quoted, checked by its type", typ: config.Type{Type: config.TypeString, MaxLength: ptr(3), Description: "A service."},
			text: `"api"`, want: "api", refused: `"frontend"`, wantErr: `{custom} "frontend": longer than 3 characters`,
			wantSchema: map[string]any{"type": "string", "maxLength": 3, "description": "A service."},
		},
		{
			name: "a string with an enum, by its values", typ: config.Type{Type: config.TypeString, Enum: []any{"dev", "prod"}},
			text: "dev", want: "dev", refused: "qa",
			wantSchema: map[string]any{"type": "string", "enum": []any{"dev", "prod"}},
		},
		{
			name: "an integer", typ: config.Type{Type: config.TypeInteger, Maximum: ptr(5.0)},
			text: "5", want: int64(5), refused: "6", wantErr: `{custom} "6": greater than 5`,
			wantSchema: map[string]any{"type": "integer", "maximum": 5.0},
		},
		{
			name: "a number", typ: config.Type{Type: config.TypeNumber, Minimum: ptr(0.5)},
			text: "0.5", want: 0.5, refused: "0.4", wantErr: `{custom} "0.4": less than 0.5`,
			wantSchema: map[string]any{"type": "number", "minimum": 0.5},
		},
		{
			name: "a boolean", typ: config.Type{Type: config.TypeBoolean, Enum: []any{true}},
			text: "true", want: true, refused: "false", wantErr: `{custom} "false": not one of true`,
			wantSchema: map[string]any{"type": "boolean", "enum": []any{true}},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Arrange
			types, err := NewTypes(map[string]config.Type{"custom": tt.typ})
			require.NoError(t, err)

			// Act
			d := declare(t, "{custom}", types)

			// Assert
			pt := d.types[0]
			assert.Equal(t, ParameterType{Name: "custom", Description: tt.typ.Description, Schema: tt.wantSchema}, ParameterType{Name: pt.Name, Description: pt.Description, Schema: pt.Schema, Builtin: pt.Builtin})
			re := regexp.MustCompile(d.Regexp)
			match := re.FindStringSubmatch(tt.text)
			require.NotNil(t, match, "%q does not match %q", tt.text, d.Regexp)
			got, err := d.Values(t.Context(), match[1:], nil, nil)
			require.NoError(t, err)
			assert.Equal(t, []any{tt.want}, got)
			match = re.FindStringSubmatch(tt.refused)
			if tt.wantErr == "" {
				assert.Nil(t, match, "an enum's pattern takes only its values")
				return
			}
			require.NotNil(t, match)
			assert.EqualError(t, d.Check(match[1:]), tt.wantErr)
		})
	}
}

func TestNewTypesRefuses(t *testing.T) {
	// Act
	_, err := NewTypes(map[string]config.Type{"pause": {Type: "duration"}})

	// Assert
	assert.EqualError(t, err, `runtime: type "pause": "duration" is not string, integer, number or boolean`)
}

func TestWithCheck(t *testing.T) {
	errUnknown := errors.New("unknown")
	check := func(v any) error {
		if v != "OK" {
			return errUnknown
		}
		return nil
	}
	tests := []struct {
		name    string
		text    string
		wantErr error
	}{
		{name: "a value the check takes", text: "OK"},
		{name: "a value the check refuses", text: "DONE", wantErr: errUnknown},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Arrange
			types, err := NewTypes(nil, WithCheck("status", check, map[string]any{"enum": []any{"OK"}}))
			require.NoError(t, err)
			d := declare(t, "{status}", types)

			// Act
			err = d.Check([]string{tt.text})

			// Assert
			assert.ErrorIs(t, err, tt.wantErr)
			assert.Equal(t, map[string]any{"type": "string", "enum": []any{"OK"}}, types.byName["status"].Schema)
			assert.Equal(t, map[string]any{"type": "string"}, builtinTypes(t).byName["status"].Schema, "another registry keeps its own schema")
		})
	}
}

func TestTypesAll(t *testing.T) {
	// Arrange
	types, err := NewTypes(map[string]config.Type{"environment": {Type: config.TypeString}})
	require.NoError(t, err)

	// Act
	got := types.All()

	// Assert
	var names []string
	for _, pt := range got {
		names = append(names, pt.Name)
	}
	assert.True(t, slices.IsSorted(names), names)
	assert.ElementsMatch(t, append(expression.Names(), "table", "docstring", "environment"), names)
}

func TestParameterTypeValue(t *testing.T) {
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
			pt, p := parameter(t, tt.placeholder)

			// Act
			got, err := pt.value(p, tt.text, nil)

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

func TestParameterTypeValueFills(t *testing.T) {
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
			pt, p := parameter(t, tt.placeholder)

			// Act
			got, err := pt.value(p, tt.text, fill)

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
