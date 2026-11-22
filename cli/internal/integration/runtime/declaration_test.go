package runtime

import (
	"errors"
	"regexp"
	"slices"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/delfimarime/hecate/plugin-sdk/step"
	"github.com/delfimarime/hecate/plugin-sdk/step/expression"
)

func TestParse(t *testing.T) {
	tests := []struct {
		name        string
		declaration string
		text        string
		want        []string
	}{
		{name: "words only", declaration: "a commit is pushed", text: "a commit is pushed", want: []string{}},
		{name: "string", declaration: "the project {string}", text: `the project "group/x"`, want: []string{"group/x"}},
		{name: "escaped quote", declaration: "log should contain {string}", text: `log should contain "say \"hi\""`, want: []string{`say \"hi\"`}},
		{name: "int", declaration: "the merge request {int} is open", text: "the merge request 42 is open", want: []string{"42"}},
		{name: "float", declaration: "ratio {float}", text: "ratio 0.5", want: []string{"0.5"}},
		{name: "bool", declaration: "enabled {bool}", text: "enabled true", want: []string{"true"}},
		{name: "duration", declaration: "take at most {duration}", text: "take at most 1h30m", want: []string{"1h30m"}},
		{name: "date", declaration: "on {date}", text: "on 2026-11-22", want: []string{"2026-11-22"}},
		{name: "timestamp", declaration: "at {timestamp}", text: "at 2026-11-22T10:00:00+02:00", want: []string{"2026-11-22T10:00:00+02:00"}},
		{name: "size", declaration: "at most {size}", text: "at most 1.5GB", want: []string{"1.5GB"}},
		{name: "url", declaration: "registry {url}", text: `registry "https://registry.local/v2/"`, want: []string{"https://registry.local/v2/"}},
		{name: "status", declaration: "status should be {status}", text: "status should be SUCCEEDED", want: []string{"SUCCEEDED"}},
		{name: "enum", declaration: "start {enum:AUTO,MANUAL}", text: "start MANUAL", want: []string{"MANUAL"}},
		{name: "an enum's words are literal", declaration: "use {enum:a.b,c}", text: "use a.b", want: []string{"a.b"}},
		{name: "regexp", declaration: "log should match {regexp}", text: `log should match "ok\s+\d+"`, want: []string{`ok\s+\d+`}},
		{name: "glob", declaration: "a branch matching {glob}", text: `a branch matching "release/*"`, want: []string{"release/*"}},
		{name: "string list", declaration: "the services {[]string}", text: `the services "api", "web","worker"`, want: []string{`"api", "web","worker"`}},
		{name: "int list", declaration: "ports {[]int}", text: "ports 80, 443", want: []string{"80, 443"}},
		{name: "a bare dynamic int", declaration: "the merge request {int} is open", text: "the merge request {{ .Values.mr }} is open", want: []string{"{{ .Values.mr }}"}},
		{name: "a bare dynamic value", declaration: "take at most {duration}", text: "take at most {{ .Values.limit }}", want: []string{"{{ .Values.limit }}"}},
		{name: "a bare dynamic list", declaration: "ports {[]int}", text: "ports {{ .Values.ports }}", want: []string{"{{ .Values.ports }}"}},
		{name: "a dynamic URL", declaration: "registry {url}", text: `registry "{{ .Values.registry }}/v2/"`, want: []string{"{{ .Values.registry }}/v2/"}},
		{name: "words are literal", declaration: "job (a) costs 1.5$", text: "job (a) costs 1.5$", want: []string{}},
		{name: "table ends with the colon", declaration: "the jobs should be {table}", text: "the jobs should be:", want: []string{}},
		{name: "doc string after a value", declaration: "the file {string} is staged with {docstring}", text: `the file "VERSION" is staged with:`, want: []string{"VERSION"}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Arrange
			d, err := Parse(tt.declaration)
			require.NoError(t, err)

			// Act
			got := regexp.MustCompile(d.Regexp).FindStringSubmatch(tt.text)

			// Assert
			require.NotNil(t, got, "%q does not match %q", tt.text, d.Regexp)
			assert.Equal(t, tt.want, got[1:])
			assert.Len(t, d.Parameters, len(tt.want))
		})
	}
}

func TestParseRejectsAnotherText(t *testing.T) {
	tests := []struct {
		name        string
		declaration string
		text        string
	}{
		{"anchored at the start", "a commit is pushed", "then a commit is pushed"},
		{"anchored at the end", "a commit is pushed", `a commit is pushed to "main"`},
		{"an int is bare", "the merge request {int} is open", `the merge request "42" is open`},
		{"a duration has a unit", "take at most {duration}", "take at most 20"},
		{"a duration is Go syntax", "take at most {duration}", "take at most 20 minutes"},
		{"an enum takes only its words", "start {enum:AUTO,MANUAL}", "start LATER"},
		{"a size has a unit", "at most {size}", "at most 15"},
		{"a status takes no dynamic value", "status should be {status}", "status should be {{ .Values.status }}"},
		{"a bool takes no dynamic value", "enabled {bool}", "enabled {{ .Values.enabled }}"},
		{"an enum takes no dynamic value", "start {enum:AUTO,MANUAL}", "start {{ .Values.mode }}"},
		{"a dynamic int is bare", "the merge request {int} is open", `the merge request "{{ .Values.mr }}" is open`},
		{"a table needs the colon", "the jobs should be {table}", "the jobs should be"},
		{"a timestamp has an offset", "at {timestamp}", "at 2026-11-22T10:00:00"},
		{"a glob is quoted", "a branch matching {glob}", "a branch matching release/*"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Arrange
			d, err := Parse(tt.declaration)
			require.NoError(t, err)

			// Act
			got := regexp.MustCompile(d.Regexp).MatchString(tt.text)

			// Assert
			assert.False(t, got)
		})
	}
}

func TestDeclareRefuses(t *testing.T) {
	tests := []struct {
		name       string
		expression expression.Expression
		types      map[string]Custom
		wantErr    string
	}{
		{
			name:       "a parameter type with no capture",
			expression: expression.Expression{Text: "job {name}", Words: []string{"job ", ""}, Parameters: []expression.Parameter{{Name: "name", Type: "name"}}},
			wantErr:    `runtime: "job {name}": {name} has no capture`,
		},
		{
			name:       "a custom placeholder the configuration does not define",
			expression: expression.MustParse("deploy to {environment}"),
			wantErr:    `runtime: "deploy to {environment}": {environment} is not a type the configuration defines`,
		},
		{
			name:       "a custom type on a base that is not a scalar",
			expression: expression.MustParse("deploy {services}"),
			types:      map[string]Custom{"services": {Base: expression.Parameter{Type: "[]string"}}},
			wantErr:    `runtime: "deploy {services}": {services}: {[]string} is not string, int, float, bool or enum`,
		},
		{
			name:       "a custom type on a scalar base that is not one of the five",
			expression: expression.MustParse("wait {pause}"),
			types:      map[string]Custom{"pause": {Base: expression.Parameter{Type: "duration"}}},
			wantErr:    `runtime: "wait {pause}": {pause}: {duration} is not string, int, float, bool or enum`,
		},
		{
			name:       "words that do not surround the parameters",
			expression: expression.Expression{Text: "job {string}", Parameters: []expression.Parameter{{Name: "string", Type: "string"}}},
			wantErr:    "0 words around 1 parameters",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Act
			_, err := Declare(tt.expression, tt.types)

			// Assert
			assert.ErrorContains(t, err, tt.wantErr)
		})
	}
}

func TestParseRefuses(t *testing.T) {
	tests := []struct {
		name        string
		declaration string
		wantErr     string
	}{
		{name: "a declaration that does not parse", declaration: "job {Name}", wantErr: "expression: invalid declaration"},
		{name: "a custom placeholder, which only plugins' sentences resolve", declaration: "job {name}", wantErr: "{name} is not a type the configuration defines"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Act
			_, err := Parse(tt.declaration)

			// Assert
			assert.ErrorContains(t, err, tt.wantErr)
		})
	}
}

func TestMustParse(t *testing.T) {
	assert.Equal(t, `^the project "((?:[^"\\]|\\.)*)"$`, MustParse("the project {string}").Regexp)
	assert.Panics(t, func() { MustParse("job {Name}") })
}

// atMost is the check of a custom type whose values are at most limit.
func atMost(limit int64) func(any) error {
	return func(v any) error {
		if v.(int64) > limit { //nolint:forcetypeassert // an int's value
			return errors.New("too many")
		}
		return nil
	}
}

func oneOf(choices ...string) func(any) error {
	return func(v any) error {
		if !slices.Contains(choices, v.(string)) { //nolint:forcetypeassert // a string's value
			return errors.New("not a choice")
		}
		return nil
	}
}

func TestDeclareCustom(t *testing.T) {
	types := map[string]Custom{
		"service":     {Base: expression.Parameter{Type: "string"}, Check: oneOf("api", "web")},
		"environment": {Base: expression.Parameter{Type: "enum", Choices: []string{"dev", "prod"}}, Check: oneOf("dev", "prod")},
		"replicas":    {Base: expression.Parameter{Type: "int"}, Check: atMost(5)},
		"ratio":       {Base: expression.Parameter{Type: "float"}, Check: func(any) error { return nil }},
		"dry_run":     {Base: expression.Parameter{Type: "bool"}, Check: func(any) error { return nil }},
	}
	tests := []struct {
		name        string
		declaration string
		text        string
		resolve     Resolver
		want        []any
		wantErr     string
	}{
		{name: "a string, quoted", declaration: "deploy {service}", text: `deploy "api"`, want: []any{"api"}},
		{name: "an enum, by its values", declaration: "deploy to {environment}", text: "deploy to prod", want: []any{"prod"}},
		{name: "an integer", declaration: "scale to {replicas}", text: "scale to 3", want: []any{int64(3)}},
		{name: "a number", declaration: "ratio {ratio}", text: "ratio 0.5", want: []any{0.5}},
		{name: "a boolean", declaration: "dry run {dry_run}", text: "dry run true", want: []any{true}},
		{name: "a dynamic value, filled then checked", declaration: "deploy {service}", text: `deploy "{{ .service }}"`, resolve: resolver(map[string]string{"service": "web"}), want: []any{"web"}},
		{name: "a bare dynamic integer, filled then checked", declaration: "scale to {replicas}", text: "scale to {{ .n }}", resolve: resolver(map[string]string{"n": "9"}), wantErr: `{replicas} "{{ .n }}": too many`},
		{name: "a string the type refuses", declaration: "deploy {service}", text: `deploy "db"`, wantErr: `{service} "db": not a choice`},
		{name: "an integer the type refuses", declaration: "scale to {replicas}", text: "scale to 6", wantErr: `{replicas} "6": too many`},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Arrange
			d, err := Declare(expression.MustParse(tt.declaration), types)
			require.NoError(t, err)
			match := regexp.MustCompile(d.Regexp).FindStringSubmatch(tt.text)
			require.NotNil(t, match, "%q does not match %q", tt.text, d.Regexp)

			// Act
			got, err := d.Values(t.Context(), match[1:], nil, tt.resolve)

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

func TestDeclarationCheckCustom(t *testing.T) {
	types := map[string]Custom{
		"service":  {Base: expression.Parameter{Type: "string"}, Check: oneOf("api", "web")},
		"replicas": {Base: expression.Parameter{Type: "int"}, Check: atMost(5)},
	}
	tests := []struct {
		name        string
		declaration string
		text        string
		wantErr     []string
	}{
		{name: "literal values the types take", declaration: "deploy {service} with {replicas}", text: `deploy "api" with 5`},
		{
			name:        "each literal value a type refuses",
			declaration: "deploy {service} with {replicas}",
			text:        `deploy "db" with 6`,
			wantErr:     []string{`{service} "db": not a choice`, `{replicas} "6": too many`},
		},
		{name: "a quoted dynamic value is known only when the step runs", declaration: "deploy {service}", text: `deploy "{{ .service }}"`},
		{name: "a bare dynamic value is known only when the step runs", declaration: "scale to {replicas}", text: "scale to {{ .n }}"},
		{name: "a built-in placeholder is not checked", declaration: "log should match {regexp}", text: `log should match "(unclosed"`},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Arrange
			d, err := Declare(expression.MustParse(tt.declaration), types)
			require.NoError(t, err)
			match := regexp.MustCompile(d.Regexp).FindStringSubmatch(tt.text)
			require.NotNil(t, match, "%q does not match %q", tt.text, d.Regexp)

			// Act
			err = d.CheckCustom(match[1:])

			// Assert
			if tt.wantErr == nil {
				assert.NoError(t, err)
				return
			}
			for _, want := range tt.wantErr {
				assert.ErrorContains(t, err, want)
			}
		})
	}
}

func TestDeclareCustomRejectsAnotherText(t *testing.T) {
	types := map[string]Custom{
		"service":     {Base: expression.Parameter{Type: "string"}},
		"environment": {Base: expression.Parameter{Type: "enum", Choices: []string{"dev", "prod"}}},
		"replicas":    {Base: expression.Parameter{Type: "int"}},
		"dry_run":     {Base: expression.Parameter{Type: "bool"}},
	}
	tests := []struct {
		name        string
		declaration string
		text        string
	}{
		{"a string is quoted", "deploy {service}", "deploy api"},
		{"an enum is bare", "deploy to {environment}", `deploy to "prod"`},
		{"an enum takes only its values", "deploy to {environment}", "deploy to qa"},
		{"an enum takes no dynamic value", "deploy to {environment}", "deploy to {{ .env }}"},
		{"an integer is bare", "scale to {replicas}", `scale to "3"`},
		{"an integer is whole", "scale to {replicas}", "scale to 2.5"},
		{"a boolean takes no dynamic value", "dry run {dry_run}", "dry run {{ .dry }}"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Arrange
			d, err := Declare(expression.MustParse(tt.declaration), types)
			require.NoError(t, err)

			// Act
			got := regexp.MustCompile(d.Regexp).MatchString(tt.text)

			// Assert
			assert.False(t, got)
		})
	}
}

func TestDeclarationValues(t *testing.T) {
	values := map[string]string{"job": "build", "limit": "5m", "branch": "main", "sha": "abc"}
	tests := []struct {
		name        string
		declaration string
		captures    []string
		block       any
		resolve     Resolver
		want        []any
		wantErr     string
	}{
		{
			name:        "converts each capture",
			declaration: "job {string} should take at most {duration}",
			captures:    []string{"build", "5m"},
			want:        []any{"build", 5 * time.Minute},
		},
		{
			name:        "a nil resolve leaves dynamic values as written",
			declaration: "job {string}",
			captures:    []string{"{{ .job }}"},
			want:        []any{"{{ .job }}"},
		},
		{
			name:        "fills each capture first",
			declaration: "job {string} should take at most {duration}",
			captures:    []string{"{{ .job }}", "{{ .limit }}"},
			resolve:     resolver(values),
			want:        []any{"build", 5 * time.Minute},
		},
		{
			name:        "fills each table cell",
			declaration: "started with the variables {table}",
			block:       step.Table{Header: []string{"name", "value"}, Rows: [][]string{{"ref", "{{ .branch }}"}}},
			resolve:     resolver(values),
			want:        []any{step.Table{Header: []string{"name", "value"}, Rows: [][]string{{"ref", "main"}}}},
		},
		{
			name:        "fills the doc string",
			declaration: "the file {string} is staged with {docstring}",
			captures:    []string{"VERSION"},
			block:       step.DocString{Content: "{{ .sha }}", MediaType: "text"},
			resolve:     resolver(values),
			want:        []any{"VERSION", step.DocString{Content: "abc", MediaType: "text"}},
		},
		{
			name:        "a capture it cannot fill",
			declaration: "job {string}",
			captures:    []string{"{{ .missing }}"},
			resolve:     resolver(values),
			wantErr:     "no value",
		},
		{
			name:        "a table cell it cannot fill",
			declaration: "started with the variables {table}",
			block:       step.Table{Header: []string{"name"}, Rows: [][]string{{"{{ .missing }}"}}},
			resolve:     resolver(values),
			wantErr:     "{table} row 2: no value",
		},
		{
			name:        "a doc string it cannot fill",
			declaration: "staged with {docstring}",
			block:       step.DocString{Content: "{{ .missing }}"},
			resolve:     resolver(values),
			wantErr:     "{docstring}: no value",
		},
		{
			name:        "a capture that does not convert",
			declaration: "log should match {regexp}",
			captures:    []string{"(unclosed"},
			wantErr:     `{regexp} "(unclosed"`,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Arrange
			d := MustParse(tt.declaration)

			// Act
			got, err := d.Values(t.Context(), tt.captures, tt.block, tt.resolve)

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
