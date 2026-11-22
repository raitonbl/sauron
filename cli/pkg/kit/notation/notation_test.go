package notation

import (
	"reflect"
	"regexp"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestParse(t *testing.T) {
	tests := []struct {
		name        string
		declaration string
		text        string
		want        []string
		wantBlock   Block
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
		{name: "regexp", declaration: "log should match {regexp}", text: `log should match "ok\s+\d+"`, want: []string{`ok\s+\d+`}},
		{name: "glob", declaration: "a branch matching {glob}", text: `a branch matching "release/*"`, want: []string{"release/*"}},
		{name: "string list", declaration: "the services {[]string}", text: `the services "api", "web","worker"`, want: []string{`"api", "web","worker"`}},
		{name: "int list", declaration: "ports {[]int}", text: "ports 80, 443", want: []string{"80, 443"}},
		{name: "a bare dynamic int", declaration: "the merge request {int} is open", text: "the merge request {{ .Values.mr }} is open", want: []string{"{{ .Values.mr }}"}},
		{name: "a bare dynamic value", declaration: "take at most {duration}", text: "take at most {{ .Values.limit }}", want: []string{"{{ .Values.limit }}"}},
		{name: "a bare dynamic list", declaration: "ports {[]int}", text: "ports {{ .Values.ports }}", want: []string{"{{ .Values.ports }}"}},
		{name: "a dynamic URL", declaration: "registry {url}", text: `registry "{{ .Values.registry }}/v2/"`, want: []string{"{{ .Values.registry }}/v2/"}},
		{name: "words are literal", declaration: "job (a) costs 1.5$", text: "job (a) costs 1.5$", want: []string{}},
		{name: "table ends with the colon", declaration: "the jobs should be {table}", text: "the jobs should be:", want: []string{}, wantBlock: TableBlock},
		{name: "doc string after a value", declaration: "the file {string} is staged with {docstring}", text: `the file "VERSION" is staged with:`, want: []string{"VERSION"}, wantBlock: DocStringBlock},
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
			assert.Len(t, d.Types, len(tt.want))
			assert.Equal(t, tt.wantBlock, d.Block)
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

func TestParseRejectsTheDeclaration(t *testing.T) {
	tests := []struct {
		name        string
		declaration string
		wantErr     string
	}{
		{"unknown placeholder", "job {name} exists", "unknown placeholder {name}"},
		{"block not last", "the jobs {table} should be", "{table} must end the declaration"},
		{"empty enum value", "start {enum:AUTO,}", "{enum} has an empty value"},
		{"stray brace", "job } exists", "a brace outside a placeholder"},
		{"unclosed brace", "job {string exists", "a brace outside a placeholder"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Act
			_, err := Parse(tt.declaration)

			// Assert
			require.ErrorIs(t, err, ErrDeclaration)
			assert.ErrorContains(t, err, tt.wantErr)
		})
	}
}

func TestMustParse(t *testing.T) {
	assert.Equal(t, `^the project "((?:[^"\\]|\\.)*)"$`, MustParse("the project {string}").Regexp)
	assert.Panics(t, func() { MustParse("job {name}") })
}

type status string

func TestDeclarationAccepts(t *testing.T) {
	tests := []struct {
		name        string
		declaration string
		params      []reflect.Type
		wantErr     string
	}{
		{name: "the placeholders' own types", declaration: "job {string} took {duration} on {date}", params: []reflect.Type{typeOfString, typeOfDuration, typeOfDate}},
		{name: "a kind of the same family", declaration: "merge request {int} is {status}", params: []reflect.Type{reflect.TypeFor[int](), reflect.TypeFor[status]()}},
		{name: "any value", declaration: "value {float}", params: []reflect.Type{reflect.TypeFor[any]()}},
		{name: "a list of another int", declaration: "ports {[]int}", params: []reflect.Type{reflect.TypeFor[[]int32]()}},
		{name: "godog's own table", declaration: "the jobs should be {table}", params: []reflect.Type{typeOfGodogTable}},
		{name: "a Table", declaration: "the jobs should be {table}", params: []reflect.Type{typeOfTable}},
		{name: "a DocString", declaration: "staged with {docstring}", params: []reflect.Type{typeOfDocString}},
		{name: "too few", declaration: "job {string} took {duration}", params: []reflect.Type{typeOfString}, wantErr: "has 2 values, the function takes 1"},
		{name: "the block is counted", declaration: "the jobs should be {table}", params: nil, wantErr: "has 1 values, the function takes 0"},
		{name: "a duration is not an int64", declaration: "took {duration}", params: []reflect.Type{typeOfInt}, wantErr: "{duration} cannot be a int64"},
		{name: "a string is not an int", declaration: "job {string}", params: []reflect.Type{reflect.TypeFor[int]()}, wantErr: "{string} cannot be a int"},
		{name: "a table is not a doc string", declaration: "staged with {docstring}", params: []reflect.Type{typeOfGodogTable}, wantErr: "its block cannot be a *messages.PickleTable"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Arrange
			d := MustParse(tt.declaration)

			// Act
			err := d.Accepts(tt.params)

			// Assert
			if tt.wantErr != "" {
				assert.ErrorContains(t, err, tt.wantErr)
				return
			}
			assert.NoError(t, err)
		})
	}
}
