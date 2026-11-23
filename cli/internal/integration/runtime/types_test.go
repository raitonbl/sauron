package runtime

import (
	"errors"
	"reflect"
	"regexp"
	"slices"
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

// single is the Declaration of placeholder alone, such as `{int}` or `"{string}"`.
func single(t *testing.T, placeholder string) Declaration {
	t.Helper()
	return declare(t, placeholder, builtinTypes(t))
}

func mustGlob(t *testing.T, s string) step.Glob {
	t.Helper()
	g, err := step.ParseGlob(s)
	require.NoError(t, err)
	return g
}

// samples are a valid text of every parameter type, written bare.
var samples = map[string]string{
	"string": "x", "regexp": `a\d`, "glob": "a*", "url": "https://x.local", "status": "OK",
	"int": "1", "float": "0.5", "bool": "true", "duration": "1m", "date": "2026-11-22",
	"timestamp": "2026-11-22T10:00:00Z", "size": "1KB", "[]string": "a, b", "[]int": "1, 2",
	"[]float": "0.5, 1", "[]bool": "true, false", "enum": "A",
}

// placeholderOf is how a declaration writes a placeholder of the type name.
func placeholderOf(name string) string {
	if name == "enum" {
		return "{enum:A}"
	}
	return "{" + name + "}"
}

func TestNewTypesHasEveryBuiltin(t *testing.T) {
	types := builtinTypes(t)
	for _, name := range expression.Names() {
		t.Run(name, func(t *testing.T) {
			// Arrange
			sample, ok := samples[name]
			require.True(t, ok, "{%s} has no sample", name)
			want, _ := expression.GoType(name)

			// Act
			d := declare(t, placeholderOf(name), types)

			// Assert
			pt := d.types[0]
			got, err := d.value(0, sample, nil)
			require.NoError(t, err)
			assert.True(t, pt.Builtin)
			assert.NotEmpty(t, pt.Description)
			assert.NotEmpty(t, pt.Schema)
			assert.Equal(t, want, reflect.TypeOf(got))
			assert.Regexp(t, d.Regexp, sample)
			assert.Regexp(t, d.Regexp, "x{{ .Values.y }}z", "any value may hold a dynamic value")
			assert.Equal(t, expression.Quotable(name), pt.quotable)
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
			assert.Nil(t, pt.literal, "a block captures nothing")
		})
	}
}

//go:fix inline
func ptr[T any](v T) *T { return new(v) }

func TestNewTypesCustom(t *testing.T) {
	tests := []struct {
		name       string
		typ        config.Type
		decl       string
		text       string
		want       any
		refused    string
		wantErr    string
		wantSchema map[string]any
	}{
		{
			name: "a string, quoted, checked by its type", typ: config.Type{Type: config.TypeString, MaxLength: new(3), Description: "A service."},
			decl: `"{custom}"`, text: `"api"`, want: "api", refused: `"frontend"`, wantErr: `{custom} "frontend": longer than 3 characters`,
			wantSchema: map[string]any{"type": "string", "maxLength": 3, "description": "A service."},
		},
		{
			name: "a string, bare", typ: config.Type{Type: config.TypeString, MaxLength: new(3)},
			text: "api", want: "api", refused: "frontend", wantErr: `{custom} "frontend": longer than 3 characters`,
			wantSchema: map[string]any{"type": "string", "maxLength": 3},
		},
		{
			name: "a string with an enum, by its values", typ: config.Type{Type: config.TypeString, Enum: []any{"dev", "prod"}},
			text: "dev", want: "dev", refused: "qa",
			wantSchema: map[string]any{"type": "string", "enum": []any{"dev", "prod"}},
		},
		{
			name: "an integer", typ: config.Type{Type: config.TypeInteger, Maximum: new(5.0)},
			text: "5", want: int64(5), refused: "6", wantErr: `{custom} "6": greater than 5`,
			wantSchema: map[string]any{"type": "integer", "maximum": 5.0},
		},
		{
			name: "a number", typ: config.Type{Type: config.TypeNumber, Minimum: new(0.5)},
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

			decl := tt.decl
			if decl == "" {
				decl = "{custom}"
			}

			// Act
			d := declare(t, decl, types)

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
		{placeholder: `"{string}"`, text: `say \"hi\"`, want: `say "hi"`},
		{placeholder: "{string}", text: `a\"b`, want: `a\"b`},
		{placeholder: `"{regexp}"`, text: `ok\s+\d+`, want: regexp.MustCompile(`ok\s+\d+`)},
		{placeholder: "{regexp}", text: `ok\d+`, want: regexp.MustCompile(`ok\d+`)},
		{placeholder: `"{regexp}"`, text: `(unclosed`, wantErr: `{regexp} "(unclosed"`},
		{placeholder: `"{glob}"`, text: "release/*", want: mustGlob(t, "release/*")},
		{placeholder: `"{glob}"`, text: "release/[ab]", wantErr: "only * and ? are supported"},
		{placeholder: `"{url}"`, text: "https://registry.local/v2/", want: "https://registry.local/v2/"},
		{placeholder: `"{url}"`, text: "file://", wantErr: "not an absolute URL"},
		{placeholder: "{url}", text: "registry.local", wantErr: "not an absolute URL"},
		{placeholder: "{status}", text: "SUCCEEDED", want: "SUCCEEDED"},
		{placeholder: "{enum:AUTO,MANUAL}", text: "AUTO", want: "AUTO"},
		{placeholder: "{int}", text: "-42", want: int64(-42)},
		{placeholder: "{int}", text: "99999999999999999999", wantErr: "value out of range"},
		{placeholder: "{float}", text: "0.5", want: 0.5},
		{placeholder: "{bool}", text: "false", want: false},
		{placeholder: "{duration}", text: "1h30m", want: 90 * time.Minute},
		{placeholder: "{date}", text: "2026-11-22", want: step.Date{Year: 2026, Month: time.November, Day: 22}},
		{placeholder: "{date}", text: "2026-13-01", wantErr: "month out of range"},
		{placeholder: "{timestamp}", text: "2026-11-22T10:00:00Z", want: time.Date(2026, 11, 22, 10, 0, 0, 0, time.UTC)},
		{placeholder: "{size}", text: "1.5GB", want: step.Size(1_500_000_000)},
		{placeholder: "{size}", text: "2KiB", want: step.Size(2048)},
		{placeholder: "{size}", text: "10B", want: step.Size(10)},
		{placeholder: `"{[]string}"`, text: `"api", "web \"x\""`, want: []string{"api", `web "x"`}},
		{placeholder: "{[]string}", text: "api,web", want: []string{"api", "web"}},
		{placeholder: "{[]int}", text: "80, 443", want: []int64{80, 443}},
		{placeholder: "{[]float}", text: "0.5,1", want: []float64{0.5, 1}},
		{placeholder: "{[]bool}", text: "true , false", want: []bool{true, false}},
	}
	for _, tt := range tests {
		t.Run(tt.placeholder+" "+tt.text, func(t *testing.T) {
			// Arrange
			d := single(t, tt.placeholder)

			// Act
			got, err := d.value(0, tt.text, nil)

			// Assert
			if tt.wantErr != "" {
				assert.ErrorContains(t, err, tt.wantErr)
				return
			}
			require.NoError(t, err)
			assert.Equal(t, tt.want, got)
			assert.Equal(t, d.Parameters[0].GoType(), reflect.TypeOf(got))
		})
	}
}

// fillValues are the values the dynamic values of TestParameterTypeValueFills read.
var fillValues = map[string]any{
	"n": "7", "x": "x", "word": "hi", "host": "registry.local", "yes": "true", "one": "1", "plus": "+5",
	"status": "succeeded", "day": "22", "time": "10:00:00", "mode": "B", "ports": "80, 443", "quote": `a"b`,
}

// realResolver is the Resolver of a scenario whose values are fillValues.
func realResolver(t *testing.T) Resolver {
	t.Helper()
	s := NewState()
	require.NoError(t, s.Open())
	for k, v := range fillValues {
		require.NoError(t, s.Set(k, v))
	}
	s.Seal()
	return NewResolver(s, RunContext{})
}

func TestParameterTypeValueFills(t *testing.T) {
	resolve := realResolver(t)
	tests := []struct {
		placeholder string
		text        string
		want        any
		wantErr     string
	}{
		{placeholder: "{string}", text: "v{{ .Values.n }}", want: "v7"},
		{placeholder: `"{string}"`, text: "say {{ .Values.word }}", want: "say hi"},
		{placeholder: `"{string}"`, text: `{{ .Values.quote }} \"q\"`, want: `a"b "q"`},
		{placeholder: `"{string}"`, text: `{{ printf "%s!" .Values.word }}`, want: "hi!"},
		{placeholder: "{url}", text: "https://{{ .Values.host }}/v2", want: "https://registry.local/v2"},
		{placeholder: `"{url}"`, text: "https://{{ .Values.host }}/v2", want: "https://registry.local/v2"},
		{placeholder: "{glob}", text: "v{{ .Values.n }}/*", want: mustGlob(t, "v7/*")},
		{placeholder: `"{glob}"`, text: "v{{ .Values.n }}/*", want: mustGlob(t, "v7/*")},
		{placeholder: `"{regexp}"`, text: `{{ .Values.n }}\d`, want: regexp.MustCompile(`7\d`)},
		{placeholder: "{int}", text: "1{{ .Values.n }}", want: int64(17)},
		{placeholder: "{float}", text: "0.{{ .Values.n }}", want: 0.7},
		{placeholder: "{bool}", text: "{{ .Values.yes }}", want: true},
		{placeholder: "{status}", text: "{{ .Values.status | upper }}", want: "SUCCEEDED"},
		{placeholder: "{duration}", text: "{{ .Values.n }}s", want: 7 * time.Second},
		{placeholder: "{date}", text: "2026-11-{{ .Values.day }}", want: step.Date{Year: 2026, Month: time.November, Day: 22}},
		{placeholder: "{timestamp}", text: "2026-11-22T{{ .Values.time }}Z", want: time.Date(2026, 11, 22, 10, 0, 0, 0, time.UTC)},
		{placeholder: "{size}", text: "{{ .Values.n }}KiB", want: step.Size(7 << 10)},
		{placeholder: "{enum:A,B}", text: "{{ .Values.mode }}", want: "B"},
		{placeholder: "{[]string}", text: "a, v{{ .Values.n }}", want: []string{"a", "v7"}},
		{placeholder: `"{[]string}"`, text: `"a b", "v{{ .Values.n }}"`, want: []string{"a b", "v7"}},
		{placeholder: "{[]int}", text: "1, {{ .Values.n }}", want: []int64{1, 7}},
		{placeholder: "{[]int}", text: "{{ .Values.ports }}", want: []int64{80, 443}},
		{placeholder: "{[]float}", text: "0.5, {{ .Values.n }}", want: []float64{0.5, 7}},
		{placeholder: "{[]bool}", text: "true, {{ .Values.yes }}", want: []bool{true, true}},
		{placeholder: "{duration}", text: "2026.{{.Values.x}}s", wantErr: `{duration} "2026.{{.Values.x}}s": filled as "2026.xs": not a duration`},
		{placeholder: "{enum:A,B}", text: "{{ .Values.word }}", wantErr: `{enum:A,B} "{{ .Values.word }}": filled as "hi": not one of A, B`},
		{placeholder: "{bool}", text: "{{ .Values.one }}", wantErr: `{bool} "{{ .Values.one }}": filled as "1": not a bool`},
		{placeholder: "{int}", text: "{{ .Values.plus }}", wantErr: `{int} "{{ .Values.plus }}": filled as "+5": not an int`},
		{placeholder: "{[]int}", text: "1, {{ .Values.word }}", wantErr: `{[]int} "1, {{ .Values.word }}": filled as "1, hi": not a []int`},
		{placeholder: `"{glob}"`, text: "v{{ .Values.quote }}[", wantErr: `{glob} "v{{ .Values.quote }}[": step: unsupported glob`},
		{placeholder: "{int}", text: "{{ .Values.missing }}", wantErr: `.Values.missing: map has no entry for key "missing"`},
	}
	for _, tt := range tests {
		t.Run(tt.placeholder+" "+tt.text, func(t *testing.T) {
			// Arrange
			d := single(t, tt.placeholder)
			require.Regexp(t, d.Regexp, quoted(d, tt.text))

			// Act
			got, err := d.value(0, tt.text, func(s string) (string, error) { return resolve(t.Context(), s) })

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

// quoted is text as a step writes the single value of d: between quotes where d quotes
// it, except a list, whose items carry their own.
func quoted(d Declaration, text string) string {
	if d.Parameters[0].Quoted && !d.types[0].list {
		return `"` + text + `"`
	}
	return text
}
