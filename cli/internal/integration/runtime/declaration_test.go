package runtime

import (
	"regexp"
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
		wantErr    string
	}{
		{
			name:       "a parameter type with no capture",
			expression: expression.Expression{Text: "job {name}", Words: []string{"job ", ""}, Parameters: []expression.Parameter{{Name: "name", Type: "name"}}},
			wantErr:    `runtime: "job {name}": {name} has no capture`,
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
			_, err := Declare(tt.expression)

			// Assert
			assert.ErrorContains(t, err, tt.wantErr)
		})
	}
}

func TestParseRefuses(t *testing.T) {
	_, err := Parse("job {name}")
	require.ErrorIs(t, err, expression.ErrExpression)
}

func TestMustParse(t *testing.T) {
	assert.Equal(t, `^the project "((?:[^"\\]|\\.)*)"$`, MustParse("the project {string}").Regexp)
	assert.Panics(t, func() { MustParse("job {name}") })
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
