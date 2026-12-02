package runtime

import (
	"context"
	"fmt"
	"regexp"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/raitonbl/sauron/plugin-sdk/step"
	"github.com/raitonbl/sauron/plugin-sdk/step/expression"

	"github.com/raitonbl/sauron/cli/internal/app/config"
)

func TestDeclare(t *testing.T) {
	tests := []struct {
		name        string
		declaration string
		text        string
		want        []string
	}{
		{name: "words only", declaration: "a commit is pushed", text: "a commit is pushed", want: []string{}},
		{name: "string", declaration: `the project "{string}"`, text: `the project "group/x"`, want: []string{"group/x"}},
		{name: "escaped quote", declaration: `log should contain "{string}"`, text: `log should contain "say \"hi\""`, want: []string{`say \"hi\"`}},
		{name: "int", declaration: "the merge request {int} is open", text: "the merge request 42 is open", want: []string{"42"}},
		{name: "float", declaration: "ratio {float}", text: "ratio 0.5", want: []string{"0.5"}},
		{name: "bool", declaration: "enabled {bool}", text: "enabled true", want: []string{"true"}},
		{name: "duration", declaration: "take at most {duration}", text: "take at most 1h30m", want: []string{"1h30m"}},
		{name: "date", declaration: "on {date}", text: "on 2026-11-22", want: []string{"2026-11-22"}},
		{name: "timestamp", declaration: "at {timestamp}", text: "at 2026-11-22T10:00:00+02:00", want: []string{"2026-11-22T10:00:00+02:00"}},
		{name: "size", declaration: "at most {size}", text: "at most 1.5GB", want: []string{"1.5GB"}},
		{name: "url", declaration: `registry "{url}"`, text: `registry "https://registry.local/v2/"`, want: []string{"https://registry.local/v2/"}},
		{name: "status", declaration: "status should be {status}", text: "status should be SUCCEEDED", want: []string{"SUCCEEDED"}},
		{name: "enum", declaration: "start {enum:AUTO,MANUAL}", text: "start MANUAL", want: []string{"MANUAL"}},
		{name: "an enum's words are literal", declaration: "use {enum:a.b,c}", text: "use a.b", want: []string{"a.b"}},
		{name: "regexp", declaration: `log should match "{regexp}"`, text: `log should match "ok\s+\d+"`, want: []string{`ok\s+\d+`}},
		{name: "glob", declaration: `a branch matching "{glob}"`, text: `a branch matching "release/*"`, want: []string{"release/*"}},
		{name: "string list", declaration: `the services "{[]string}"`, text: `the services "api", "web","worker"`, want: []string{`"api", "web","worker"`}},
		{name: "int list", declaration: "ports {[]int}", text: "ports 80, 443", want: []string{"80, 443"}},
		{name: "a bare dynamic int", declaration: "the merge request {int} is open", text: "the merge request {{ .Values.mr }} is open", want: []string{"{{ .Values.mr }}"}},
		{name: "a bare dynamic value", declaration: "take at most {duration}", text: "take at most {{ .Values.limit }}", want: []string{"{{ .Values.limit }}"}},
		{name: "a bare dynamic list", declaration: "ports {[]int}", text: "ports {{ .Values.ports }}", want: []string{"{{ .Values.ports }}"}},
		{name: "a dynamic URL", declaration: `registry "{url}"`, text: `registry "{{ .Values.registry }}/v2/"`, want: []string{"{{ .Values.registry }}/v2/"}},
		{name: "a bare string", declaration: "the project {string}", text: "the project group/x", want: []string{"group/x"}},
		{name: "a bare string list", declaration: "the services {[]string}", text: "the services api, web", want: []string{"api, web"}},
		{name: "a bare glob", declaration: "a branch matching {glob}", text: "a branch matching release/*", want: []string{"release/*"}},
		{name: "a dynamic value mid-value", declaration: "take at most {duration}", text: "take at most 2026.{{ .Values.n }}s", want: []string{"2026.{{ .Values.n }}s"}},
		{name: "a dynamic value mid-value in a bare string", declaration: "the project {string}", text: "the project g/{{ .Values.p }}-x", want: []string{"g/{{ .Values.p }}-x"}},
		{name: "a quoted dynamic value with quotes inside", declaration: `log should contain "{string}"`, text: `log should contain "{{ printf "%s" .Values.x }}"`, want: []string{`{{ printf "%s" .Values.x }}`}},
		{name: "a dynamic status", declaration: "status should be {status}", text: "status should be {{ .Values.status }}", want: []string{"{{ .Values.status }}"}},
		{name: "a dynamic bool", declaration: "enabled {bool}", text: "enabled {{ .Values.enabled }}", want: []string{"{{ .Values.enabled }}"}},
		{name: "a dynamic enum", declaration: "start {enum:AUTO,MANUAL}", text: "start {{ .Values.mode }}", want: []string{"{{ .Values.mode }}"}},
		{name: "a dynamic item in a bare list", declaration: "ports {[]int}", text: "ports 80, {{ .Values.port }}", want: []string{"80, {{ .Values.port }}"}},
		{name: "a dynamic item in a quoted list", declaration: `the services "{[]string}"`, text: `the services "api", "{{ .Values.s }}"`, want: []string{`"api", "{{ .Values.s }}"`}},
		{name: "words are literal", declaration: "job (a) costs 1.5$", text: "job (a) costs 1.5$", want: []string{}},
		{name: "table ends with the colon", declaration: "the jobs should be {table}", text: "the jobs should be:", want: []string{}},
		{name: "doc string after a value", declaration: `the file "{string}" is staged with {docstring}`, text: `the file "VERSION" is staged with:`, want: []string{"VERSION"}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Arrange
			d := declare(t, tt.declaration, builtinTypes(t))

			// Act
			got := regexp.MustCompile(d.Regexp).FindStringSubmatch(tt.text)

			// Assert
			require.NotNil(t, got, "%q does not match %q", tt.text, d.Regexp)
			assert.Equal(t, tt.want, got[1:])
			assert.Len(t, d.Parameters, len(tt.want))
		})
	}
}

func TestDeclareRejectsAnotherText(t *testing.T) {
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
		{"a dynamic int is bare", "the merge request {int} is open", `the merge request "{{ .Values.mr }}" is open`},
		{"a table needs the colon", "the jobs should be {table}", "the jobs should be"},
		{"a timestamp has an offset", "at {timestamp}", "at 2026-11-22T10:00:00"},
		{"a quoted glob is quoted", `a branch matching "{glob}"`, "a branch matching release/*"},
		{"a bare string is not quoted", "the project {string}", `the project "group/x"`},
		{"a bare string has no whitespace", "the project {string}", "the project group x"},
		{"a bare value has whitespace only inside a dynamic value", "take at most {duration}", "take at most {{ .Values.n }} s"},
		{"a bare list item has no quote", "the services {[]string}", `the services "api", web`},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Arrange
			d := declare(t, tt.declaration, builtinTypes(t))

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
		wantMsg    string
	}{
		{
			name:       "a parameter type with no capture",
			expression: expression.Expression{Text: "job {name}", Words: []string{"job ", ""}, Parameters: []expression.Parameter{{Name: "name", Type: "name"}}},
			wantMsg:    `runtime: "job {name}": {name} has no capture`,
		},
		{
			name:       "a block as a parameter",
			expression: expression.Expression{Text: "job {table}", Words: []string{"job ", ""}, Parameters: []expression.Parameter{{Name: "table", Type: "table"}}},
			wantMsg:    `runtime: "job {table}": {table} has no capture`,
		},
		{
			name:       "a custom placeholder named as a built-in type",
			expression: expression.Expression{Text: "deploy {string}", Words: []string{"deploy ", ""}, Parameters: []expression.Parameter{{Name: "string", Type: expression.Custom}}},
			wantMsg:    `runtime: "deploy {string}": {string} is a built-in placeholder`,
		},
		{
			name:       "a quoted built-in type that is not text",
			expression: expression.Expression{Text: `wait "{int}"`, Words: []string{"wait ", ""}, Parameters: []expression.Parameter{{Name: "int", Type: "int", Quoted: true}}},
			wantMsg:    `runtime: "wait \"{int}\"": {int} cannot be quoted`,
		},
		{
			name:       "words that do not surround the parameters",
			expression: expression.Expression{Text: "job {string}", Parameters: []expression.Parameter{{Name: "string", Type: "string"}}},
			wantMsg:    "0 words around 1 parameters",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Act
			_, err := Declare(tt.expression, builtinTypes(t))

			// Assert
			assert.ErrorContains(t, err, tt.wantMsg)
		})
	}
}

// A type only a project may define: the sentence is declared and its values pass Check, since the project-level
// check reports the type; a step that runs it all the same fails before its invoker.
func TestDeclareAnUndefinedType(t *testing.T) {
	const wantMsg = ` is a type neither the project nor the configuration defines`
	tests := []struct {
		name        string
		declaration string
		text        string
	}{
		{name: "bare", declaration: "deploy to {environment}", text: "deploy to prod"},
		{name: "quoted", declaration: `deploy to "{environment}"`, text: `deploy to "prod"`},
		{name: "beside a built-in", declaration: "scale {service} to {int}", text: "scale api to 3"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Arrange
			e := expression.MustParse(tt.declaration)
			want := fmt.Sprintf("runtime: %q: {%s}%s", tt.declaration, e.Parameters[0].Name, wantMsg)

			// Act
			d, err := Declare(e, builtinTypes(t))

			// Assert
			require.NoError(t, err)
			captures, ok := d.Match(tt.text)
			require.True(t, ok, "%q does not match %q", tt.text, d.Regexp)
			assert.NoError(t, d.Check(captures))
			step, err := NewBinder(nil).StepFunc(d, InvokerFunc(func(context.Context, []any) error { return errBoom }))
			require.NoError(t, err)
			args := make([]any, len(captures))
			for i, c := range captures {
				args[i] = c
			}
			_, stepErr := callStep(t, step, args...)
			assert.EqualError(t, stepErr, want, "the step fails before its invoker runs")
		})
	}
}

func TestDeclareAnchorsTheRegexp(t *testing.T) {
	// Act
	d := declare(t, `the project "{string}"`, builtinTypes(t))

	// Assert
	assert.Equal(t, `^the project "((?:[^\s,"{}]*\{\{(?:[^}]|\}[^}])*\}\})+[^\s,"{}]*|(?:[^"\\]|\\.)*)"$`, d.Regexp)
}

func everyBase(t *testing.T) ParameterTypes {
	t.Helper()
	types, err := NewParameterTypes(map[string]config.Type{
		"service":     {Type: config.TypeString, Pattern: "^(api|web)$"},
		"environment": {Type: config.TypeString, Enum: []any{"dev", "prod"}},
		"replicas":    {Type: config.TypeInteger, Maximum: new(5.0)},
		"ratio":       {Type: config.TypeNumber},
		"dry_run":     {Type: config.TypeBoolean},
	})
	require.NoError(t, err)
	return types
}

func TestDeclareCustom(t *testing.T) {
	types := everyBase(t)
	tests := []struct {
		name        string
		declaration string
		text        string
		resolve     Resolver
		want        []any
		wantMsg     string
	}{
		{name: "a string, quoted", declaration: `deploy "{service}"`, text: `deploy "api"`, want: []any{"api"}},
		{name: "a string, bare", declaration: "deploy {service}", text: "deploy api", want: []any{"api"}},
		{name: "an enum, by its values", declaration: "deploy to {environment}", text: "deploy to prod", want: []any{"prod"}},
		{name: "an integer", declaration: "scale to {replicas}", text: "scale to 3", want: []any{int64(3)}},
		{name: "a number", declaration: "ratio {ratio}", text: "ratio 0.5", want: []any{0.5}},
		{name: "a boolean", declaration: "dry run {dry_run}", text: "dry run true", want: []any{true}},
		{name: "a dynamic value, filled then checked", declaration: `deploy "{service}"`, text: `deploy "{{ .service }}"`, resolve: resolver(map[string]string{"service": "web"}), want: []any{"web"}},
		{name: "a bare dynamic integer, filled then checked", declaration: "scale to {replicas}", text: "scale to {{ .n }}", resolve: resolver(map[string]string{"n": "9"}), wantMsg: `{replicas} "{{ .n }}": greater than 5`},
		{name: "an enum, filled then checked against its values", declaration: "deploy to {environment}", text: "deploy to {{ .env }}", resolve: resolver(map[string]string{"env": "qa"}), wantMsg: `{environment} "{{ .env }}": filled as "qa": not an environment`},
		{name: "a boolean, filled", declaration: "dry run {dry_run}", text: "dry run {{ .dry }}", resolve: resolver(map[string]string{"dry": "false"}), want: []any{false}},
		{name: "a string the type refuses", declaration: `deploy "{service}"`, text: `deploy "db"`, wantMsg: `{service} "db": does not match ^(api|web)$`},
		{name: "an integer the type refuses", declaration: "scale to {replicas}", text: "scale to 6", wantMsg: `{replicas} "6": greater than 5`},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Arrange
			d, err := Declare(expression.MustParse(tt.declaration), types)
			require.NoError(t, err)
			match := regexp.MustCompile(d.Regexp).FindStringSubmatch(tt.text)
			require.NotNil(t, match, "%q does not match %q", tt.text, d.Regexp)

			// Act
			got, err := d.values(t.Context(), match[1:], nil, tt.resolve)

			// Assert
			if tt.wantMsg != "" {
				assert.EqualError(t, err, tt.wantMsg)
				return
			}
			require.NoError(t, err)
			assert.Equal(t, tt.want, got)
		})
	}
}

func TestDeclarationCheck(t *testing.T) {
	types := everyBase(t)
	tests := []struct {
		name        string
		declaration string
		text        string
		wantMsgs    []string
	}{
		{name: "literal values the types take", declaration: `deploy "{service}" with {replicas}`, text: `deploy "api" with 5`},
		{
			name:        "each literal value a type refuses",
			declaration: `deploy "{service}" with {replicas}`,
			text:        `deploy "db" with 6`,
			wantMsgs:    []string{`{service} "db": does not match ^(api|web)$`, `{replicas} "6": greater than 5`},
		},
		{name: "a quoted dynamic value is known only when the step runs", declaration: `deploy "{service}"`, text: `deploy "{{ .service }}"`},
		{name: "a bare dynamic value is known only when the step runs", declaration: "scale to {replicas}", text: "scale to {{ .n }}"},
		{name: "a built-in value its type refuses", declaration: `log should match "{regexp}"`, text: `log should match "(unclosed"`, wantMsgs: []string{`{regexp} "(unclosed": error parsing regexp`}},
		{name: "a built-in value its type takes", declaration: "on {date}", text: "on 2026-11-22"},
		{name: "a date that does not exist", declaration: "on {date}", text: "on 2026-13-01", wantMsgs: []string{`{date} "2026-13-01": parsing time`}},
		{name: "a dynamic value in a list is known only when the step runs", declaration: `the services "{[]string}"`, text: `the services "a", "{{ .b }}"`},
		{name: "a dynamic value mid-value is known only when the step runs", declaration: "scale to {replicas}", text: "scale to 1{{ .n }}"},
		{name: "a dynamic value that does not parse", declaration: `deploy "{service}"`, text: `deploy "{{ .service"`, wantMsgs: []string{`{service} "{{ .service": runtime: dynamic value`}},
		{name: "a dynamic value calling a function that is refused", declaration: "scale to {replicas}", text: "scale to {{ len .n }}", wantMsgs: []string{`{replicas} "{{ len .n }}": runtime: dynamic value "{{ len .n }}": function "len" is not allowed`}},
		{name: "a dynamic value in a list item that does not parse", declaration: `the services "{[]string}"`, text: `the services "a", "{{ if .b }}x{{ end }}"`, wantMsgs: []string{"if is not allowed"}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Arrange
			d, err := Declare(expression.MustParse(tt.declaration), types)
			require.NoError(t, err)
			match := regexp.MustCompile(d.Regexp).FindStringSubmatch(tt.text)
			require.NotNil(t, match, "%q does not match %q", tt.text, d.Regexp)

			// Act
			err = d.Check(match[1:])

			// Assert
			if tt.wantMsgs == nil {
				assert.NoError(t, err)
				return
			}
			for _, want := range tt.wantMsgs {
				assert.ErrorContains(t, err, want)
			}
		})
	}
}

func TestDeclareCustomRejectsAnotherText(t *testing.T) {
	types := everyBase(t)
	tests := []struct {
		name        string
		declaration string
		text        string
	}{
		{"a quoted string is quoted", `deploy "{service}"`, "deploy api"},
		{"an enum is bare", "deploy to {environment}", `deploy to "prod"`},
		{"an enum takes only its values", "deploy to {environment}", "deploy to qa"},
		{"an integer is bare", "scale to {replicas}", `scale to "3"`},
		{"an integer is whole", "scale to {replicas}", "scale to 2.5"},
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

func TestDeclareCustomRefusesQuoting(t *testing.T) {
	types := everyBase(t)
	tests := []struct {
		name        string
		declaration string
		wantMsg     string
	}{
		{"an integer", `scale to "{replicas}"`, `runtime: "scale to \"{replicas}\"": {replicas} cannot be quoted`},
		{"a number", `ratio "{ratio}"`, "{ratio} cannot be quoted"},
		{"a boolean", `dry run "{dry_run}"`, "{dry_run} cannot be quoted"},
		{"a string with an enum", `deploy to "{environment}"`, "{environment} cannot be quoted"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Act
			_, err := Declare(expression.MustParse(tt.declaration), types)

			// Assert
			assert.ErrorContains(t, err, tt.wantMsg)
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
		wantMsg     string
	}{
		{
			name:        "converts each capture",
			declaration: `job "{string}" should take at most {duration}`,
			captures:    []string{"build", "5m"},
			want:        []any{"build", 5 * time.Minute},
		},
		{
			name:        "a nil resolve leaves dynamic values as written",
			declaration: `job "{string}"`,
			captures:    []string{"{{ .job }}"},
			want:        []any{"{{ .job }}"},
		},
		{
			name:        "fills each capture first",
			declaration: `job "{string}" should take at most {duration}`,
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
			declaration: `the file "{string}" is staged with {docstring}`,
			captures:    []string{"VERSION"},
			block:       step.DocString{Content: "{{ .sha }}", MediaType: "text"},
			resolve:     resolver(values),
			want:        []any{"VERSION", step.DocString{Content: "abc", MediaType: "text"}},
		},
		{
			name:        "a capture it cannot fill",
			declaration: `job "{string}"`,
			captures:    []string{"{{ .missing }}"},
			resolve:     resolver(values),
			wantMsg:     "no value",
		},
		{
			name:        "a table cell it cannot fill",
			declaration: "started with the variables {table}",
			block:       step.Table{Header: []string{"name"}, Rows: [][]string{{"{{ .missing }}"}}},
			resolve:     resolver(values),
			wantMsg:     "{table} row 2: no value",
		},
		{
			name:        "a doc string it cannot fill",
			declaration: "staged with {docstring}",
			block:       step.DocString{Content: "{{ .missing }}"},
			resolve:     resolver(values),
			wantMsg:     "{docstring}: no value",
		},
		{
			name:        "a capture that does not convert",
			declaration: `log should match "{regexp}"`,
			captures:    []string{"(unclosed"},
			wantMsg:     `{regexp} "(unclosed"`,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Arrange
			d := declare(t, tt.declaration, builtinTypes(t))

			// Act
			got, err := d.values(t.Context(), tt.captures, tt.block, tt.resolve)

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

func TestDeclarationMatch(t *testing.T) {
	tests := []struct {
		name string
		text string
		want []string
		ok   bool
	}{
		{name: "captures every placeholder", text: `copy "a" to b`, want: []string{"a", "b"}, ok: true},
		{name: "no capture", text: "copy", want: nil},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Arrange
			d := declare(t, `copy "{string}" to {string}`, builtinTypes(t))

			// Act
			got, ok := d.Match(tt.text)

			// Assert
			assert.Equal(t, tt.ok, ok)
			assert.Equal(t, tt.want, got)
		})
	}
}

func TestDeclarationMatcher(t *testing.T) {
	// Arrange
	d := declare(t, `copy "{string}" to {string}`, builtinTypes(t))
	copied := d

	// Act
	got := d.Matcher()

	// Assert
	require.NotNil(t, got)
	assert.Equal(t, d.Regexp, got.String())
	assert.Same(t, got, copied.Matcher())
}
