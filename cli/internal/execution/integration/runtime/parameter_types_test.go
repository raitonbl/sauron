package runtime

import (
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/go-viper/mapstructure/v2"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.yaml.in/yaml/v3"

	"github.com/raitonbl/sauron/plugin-sdk/step"
	"github.com/raitonbl/sauron/plugin-sdk/step/expression"

	"github.com/raitonbl/sauron/cli/internal/app/config"
)

func mustGlob(t *testing.T, s string) step.Glob {
	t.Helper()
	g, err := step.ParseGlob(s)
	require.NoError(t, err)
	return g
}

var samples = map[string]string{
	"string": "x", "regexp": `a\d`, "glob": "a*", "url": "https://x.local", "status": "OK",
	"int": "1", "float": "0.5", "bool": "true", "duration": "1m", "date": "2026-11-22",
	"timestamp": "2026-11-22T10:00:00Z", "size": "1KB", "[]string": "a, b", "[]int": "1, 2",
	"[]float": "0.5, 1", "[]bool": "true, false", "enum": "A",
}

func placeholderOf(name string) string {
	if name == "enum" {
		return "{enum:A}"
	}
	return "{" + name + "}"
}

func TestNewParameterTypesHasEveryBuiltin(t *testing.T) {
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
			assert.NotEmpty(t, pt.Examples)
		})
	}
}

func TestBuiltinExamplesAreValues(t *testing.T) {
	types := builtinTypes(t)
	for _, name := range expression.Names() {
		for _, example := range types.byName[name].Examples {
			t.Run(name+" "+example, func(t *testing.T) {
				// Arrange
				decl := placeholderOf(name)
				if name == "enum" {
					decl = "{enum:AUTO,MANUAL}"
				}
				if strings.HasPrefix(example, `"`) {
					decl = `"` + decl + `"`
				}
				d := declare(t, decl, types)

				// Act
				match := regexp.MustCompile(d.Regexp).FindStringSubmatch(example)

				// Assert
				require.NotNil(t, match, "%q does not match %q", example, d.Regexp)
				_, err := d.values(t.Context(), match[1:], nil, nil)
				assert.NoError(t, err)
			})
		}
	}
}

func TestNewParameterTypesHasTheBlocks(t *testing.T) {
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
			assert.Nil(t, pt.literalPattern, "a block captures nothing")
			assert.NotEmpty(t, pt.Examples)
		})
	}
}

func TestNewParameterTypesCustom(t *testing.T) {
	tests := []struct {
		name         string
		typ          config.Type
		decl         string
		text         string
		want         any
		refused      string
		wantMsg      string
		wantSchema   map[string]any
		wantExamples []string
	}{
		{
			name: "a string, quoted, checked by its type", typ: config.Type{Type: config.TypeString, MaxLength: new(3), Description: "A service."},
			decl: `"{custom}"`, text: `"api"`, want: "api", refused: `"frontend"`, wantMsg: `{custom} "frontend": longer than 3 characters`,
			wantSchema: map[string]any{"type": "string", "maxLength": 3, "description": "A service."},
		},
		{
			name: "a string, bare", typ: config.Type{Type: config.TypeString, MaxLength: new(3)},
			text: "api", want: "api", refused: "frontend", wantMsg: `{custom} "frontend": longer than 3 characters`,
			wantSchema: map[string]any{"type": "string", "maxLength": 3},
		},
		{
			name: "a string with an enum, by its values", typ: config.Type{Type: config.TypeString, Enum: []any{"dev", "prod"}},
			text: "dev", want: "dev", refused: "qa",
			wantSchema: map[string]any{"type": "string", "enum": []any{"dev", "prod"}}, wantExamples: []string{"dev", "prod"},
		},
		{
			name: "an integer", typ: config.Type{Type: config.TypeInteger, Maximum: new(5.0), Examples: []any{3}},
			text: "5", want: int64(5), refused: "6", wantMsg: `{custom} "6": greater than 5`,
			wantSchema: map[string]any{"type": "integer", "maximum": 5.0, "examples": []any{3}}, wantExamples: []string{"3"},
		},
		{
			name: "a number", typ: config.Type{Type: config.TypeNumber, Minimum: new(0.5)},
			text: "0.5", want: 0.5, refused: "0.4", wantMsg: `{custom} "0.4": less than 0.5`,
			wantSchema: map[string]any{"type": "number", "minimum": 0.5},
		},
		{
			name: "a boolean", typ: config.Type{Type: config.TypeBoolean, Enum: []any{true}},
			text: "true", want: true, refused: "false", wantMsg: `{custom} "false": not one of true`,
			wantSchema: map[string]any{"type": "boolean", "enum": []any{true}}, wantExamples: []string{"true"},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Arrange
			types, err := NewParameterTypes(map[string]config.Type{"custom": tt.typ})
			require.NoError(t, err)

			decl := tt.decl
			if decl == "" {
				decl = "{custom}"
			}

			// Act
			d := declare(t, decl, types)

			// Assert
			pt := d.types[0]
			assert.Equal(t, ParameterType{Name: "custom", Description: tt.typ.Description, Schema: tt.wantSchema, Examples: append([]string{}, tt.wantExamples...)}, ParameterType{Name: pt.Name, Description: pt.Description, Schema: pt.Schema, Examples: pt.Examples, Builtin: pt.Builtin})
			re := regexp.MustCompile(d.Regexp)
			match := re.FindStringSubmatch(tt.text)
			require.NotNil(t, match, "%q does not match %q", tt.text, d.Regexp)
			got, err := d.values(t.Context(), match[1:], nil, nil)
			require.NoError(t, err)
			assert.Equal(t, []any{tt.want}, got)
			match = re.FindStringSubmatch(tt.refused)
			if tt.wantMsg == "" {
				assert.Nil(t, match, "an enum's pattern takes only its values")
				return
			}
			require.NotNil(t, match)
			assert.EqualError(t, d.Check(match[1:]), tt.wantMsg)
		})
	}
}

func TestNewParameterTypesRefuses(t *testing.T) {
	tests := []struct {
		name    string
		custom  map[string]config.Type
		wantMsg string
	}{
		{name: "a base that is not simple", custom: map[string]config.Type{"pause": {Type: "duration"}}, wantMsg: `runtime: type "pause": "duration" is not string, integer, number or boolean`},
		{name: "a built-in name", custom: map[string]config.Type{"string": {Type: config.TypeString}}, wantMsg: `runtime: type "string": {string} is a built-in placeholder`},
		{name: "a block's name", custom: map[string]config.Type{"table": {Type: config.TypeString}}, wantMsg: `runtime: type "table": {table} is a built-in placeholder`},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Act
			_, err := NewParameterTypes(tt.custom)

			// Assert
			assert.EqualError(t, err, tt.wantMsg)
		})
	}
}

func TestParameterTypesWith(t *testing.T) {
	configured := map[string]config.Type{
		"environment": {Type: config.TypeString, Enum: []any{"dev", "staging", "prod"}},
		"replicas":    {Type: config.TypeInteger},
	}
	tests := []struct {
		name    string
		project map[string]config.Type
		text    string
		wantMsg string
	}{
		{name: "no project type keeps the configuration's", text: "deploy staging with 9"},
		{name: "a project type wins over the configuration's", project: map[string]config.Type{"replicas": {Type: config.TypeInteger, Maximum: new(5.0)}}, text: "deploy staging with 9", wantMsg: `{replicas} "9": greater than 5`},
		{name: "a project type the configuration lacks", project: map[string]config.Type{"zone": {Type: config.TypeString}}, text: "deploy staging with 1"},
		{name: "a built-in name", project: map[string]config.Type{"int": {Type: config.TypeInteger}}, wantMsg: `runtime: type "int": {int} is a built-in placeholder`},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Arrange
			types, err := NewParameterTypes(configured, WithCheck("status", func(any) error { return errBoom }, nil))
			require.NoError(t, err)

			// Act
			got, err := types.With(tt.project)

			// Assert
			if tt.text == "" {
				assert.EqualError(t, err, tt.wantMsg)
				return
			}
			require.NoError(t, err)
			d := declare(t, "deploy {environment} with {replicas}", got)
			captures, ok := d.Match(tt.text)
			require.True(t, ok)
			if tt.wantMsg == "" {
				assert.NoError(t, d.Check(captures))
			} else {
				assert.EqualError(t, d.Check(captures), tt.wantMsg)
			}
			for name := range tt.project {
				assert.Contains(t, got.byName, name)
			}
			assert.ErrorIs(t, declare(t, "{status}", got).Check([]string{"OK"}), errBoom, "the options stay")
			_, inOriginal := types.byName["zone"]
			assert.False(t, inOriginal, "the receiver is left as it was")
		})
	}
}

// The table the web app's checker reads too.
func TestCheckValue(t *testing.T) {
	data, err := os.ReadFile(filepath.Join("testdata", "parameter-values.yaml"))
	require.NoError(t, err)
	var rows []struct {
		Name    string         `yaml:"name"`
		Schema  map[string]any `yaml:"schema"`
		Value   string         `yaml:"value"`
		Error   string         `yaml:"error"`
		Default any            `yaml:"default"`
	}
	require.NoError(t, yaml.Unmarshal(data, &rows))
	for _, row := range rows {
		t.Run(row.Name, func(t *testing.T) {
			// Arrange
			var typ config.Type
			require.NoError(t, mapstructure.Decode(row.Schema, &typ))
			require.Empty(t, typ.Unknown)
			if row.Default != nil {
				require.Equal(t, row.Value, config.ValueText(row.Default))
			}

			// Act
			err := CheckValue(typ, row.Value)

			// Assert
			if row.Error == "" {
				assert.NoError(t, err)
				return
			}
			assert.EqualError(t, err, row.Error)
		})
	}
}

func TestCheckValueRefusesAnUnknownType(t *testing.T) {
	// Act
	err := CheckValue(config.Type{Type: "duration"}, "1m")

	// Assert
	assert.EqualError(t, err, `runtime: "duration" is not string, integer, number or boolean`)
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
			types, err := NewParameterTypes(nil, WithCheck("status", check, map[string]any{"enum": []any{"OK"}}))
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

func TestParameterTypesAll(t *testing.T) {
	// Arrange
	types, err := NewParameterTypes(map[string]config.Type{"environment": {Type: config.TypeString}})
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
		wantMsg     string
	}{
		{placeholder: `"{string}"`, text: `say \"hi\"`, want: `say "hi"`},
		{placeholder: "{string}", text: `a\"b`, want: `a\"b`},
		{placeholder: `"{regexp}"`, text: `ok\s+\d+`, want: regexp.MustCompile(`ok\s+\d+`)},
		{placeholder: "{regexp}", text: `ok\d+`, want: regexp.MustCompile(`ok\d+`)},
		{placeholder: `"{regexp}"`, text: `(unclosed`, wantMsg: `{regexp} "(unclosed"`},
		{placeholder: `"{glob}"`, text: "release/*", want: mustGlob(t, "release/*")},
		{placeholder: `"{glob}"`, text: "release/[ab]", wantMsg: "only * and ? are supported"},
		{placeholder: `"{url}"`, text: "https://registry.local/v2/", want: "https://registry.local/v2/"},
		{placeholder: `"{url}"`, text: "file://", wantMsg: "not an absolute URL"},
		{placeholder: "{url}", text: "registry.local", wantMsg: "not an absolute URL"},
		{placeholder: "{status}", text: "SUCCEEDED", want: "SUCCEEDED"},
		{placeholder: "{enum:AUTO,MANUAL}", text: "AUTO", want: "AUTO"},
		{placeholder: "{int}", text: "-42", want: int64(-42)},
		{placeholder: "{int}", text: "99999999999999999999", wantMsg: "value out of range"},
		{placeholder: "{float}", text: "0.5", want: 0.5},
		{placeholder: "{bool}", text: "false", want: false},
		{placeholder: "{duration}", text: "1h30m", want: 90 * time.Minute},
		{placeholder: "{date}", text: "2026-11-22", want: step.Date{Year: 2026, Month: time.November, Day: 22}},
		{placeholder: "{date}", text: "2026-13-01", wantMsg: "month out of range"},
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
			if tt.wantMsg != "" {
				assert.ErrorContains(t, err, tt.wantMsg)
				return
			}
			require.NoError(t, err)
			assert.Equal(t, tt.want, got)
			assert.Equal(t, d.Parameters[0].GoType(), reflect.TypeOf(got))
		})
	}
}

var fillValues = map[string]any{
	"n": "7", "x": "x", "word": "hi", "host": "registry.local", "yes": "true", "one": "1", "plus": "+5",
	"status": "succeeded", "day": "22", "time": "10:00:00", "mode": "B", "ports": "80, 443", "quote": `a"b`,
}

func realResolver(t *testing.T) Resolver {
	t.Helper()
	s := NewState()
	s.Open()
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
		wantMsg     string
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
		{placeholder: "{duration}", text: "2026.{{.Values.x}}s", wantMsg: `{duration} "2026.{{.Values.x}}s": filled as "2026.xs": not a duration`},
		{placeholder: "{enum:A,B}", text: "{{ .Values.word }}", wantMsg: `{enum:A,B} "{{ .Values.word }}": filled as "hi": not one of A, B`},
		{placeholder: "{bool}", text: "{{ .Values.one }}", wantMsg: `{bool} "{{ .Values.one }}": filled as "1": not a bool`},
		{placeholder: "{int}", text: "{{ .Values.plus }}", wantMsg: `{int} "{{ .Values.plus }}": filled as "+5": not an int`},
		{placeholder: "{[]int}", text: "1, {{ .Values.word }}", wantMsg: `{[]int} "1, {{ .Values.word }}": filled as "1, hi": not a []int`},
		{placeholder: `"{glob}"`, text: "v{{ .Values.quote }}[", wantMsg: `{glob} "v{{ .Values.quote }}[": step: unsupported glob`},
		{placeholder: "{int}", text: "{{ .Values.missing }}", wantMsg: `.Values.missing: map has no entry for key "missing"`},
	}
	for _, tt := range tests {
		t.Run(tt.placeholder+" "+tt.text, func(t *testing.T) {
			// Arrange
			d := single(t, tt.placeholder)
			require.Regexp(t, d.Regexp, asAStepWritesIt(d, tt.text))

			// Act
			got, err := d.value(0, tt.text, func(s string) (string, error) { return resolve(t.Context(), s) })

			// Assert
			if tt.wantMsg != "" {
				assert.ErrorContains(t, err, tt.wantMsg)
				return
			}
			require.NoError(t, err)
			assert.Equal(t, tt.want, got)
		})
	}
}

// Between quotes where d quotes its value, except a list, whose items carry their own.
func asAStepWritesIt(d Declaration, text string) string {
	if d.Parameters[0].Quoted && !d.types[0].list {
		return `"` + text + `"`
	}
	return text
}

func TestAsConverter(t *testing.T) {
	tests := []struct {
		name    string
		in      string
		want    any
		wantMsg string
	}{
		{name: "a value", in: "7", want: int64(7)},
		{name: "an error leaves no value", in: "x", wantMsg: "invalid syntax"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Arrange
			convert := asConverter(func(s string) (int64, error) { return strconv.ParseInt(s, 10, 64) })

			// Act
			got, err := convert(tt.in)

			// Assert
			assert.Equal(t, tt.want, got)
			if tt.wantMsg != "" {
				assert.ErrorContains(t, err, tt.wantMsg)
			} else {
				assert.NoError(t, err)
			}
		})
	}
}
