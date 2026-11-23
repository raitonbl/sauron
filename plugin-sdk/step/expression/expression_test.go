package expression

import (
	"reflect"
	"regexp"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/delfimarime/sauron/plugin-sdk/step"
)

func TestParse(t *testing.T) {
	tests := []struct {
		name        string
		declaration string
		wantWords   []string
		wantTypes   []string
		wantQuoted  []bool
		wantBlock   Block
	}{
		{name: "words only", declaration: "a commit is pushed", wantWords: []string{"a commit is pushed"}},
		{name: "a parameter", declaration: "the project {string}", wantWords: []string{"the project ", ""}, wantTypes: []string{"string"}, wantQuoted: []bool{false}},
		{name: "parameters between words", declaration: `job "{string}" should take at most {duration} now`, wantWords: []string{"job ", " should take at most ", " now"}, wantTypes: []string{"string", "duration"}, wantQuoted: []bool{true, false}},
		{name: "adjacent parameters", declaration: "{int}{bool}", wantWords: []string{"", "", ""}, wantTypes: []string{"int", "bool"}, wantQuoted: []bool{false, false}},
		{name: "an enum", declaration: "start {enum:AUTO,MANUAL}", wantWords: []string{"start ", ""}, wantTypes: []string{"enum"}, wantQuoted: []bool{false}},
		{name: "a custom placeholder", declaration: "deploy to {environment}", wantWords: []string{"deploy to ", ""}, wantTypes: []string{"custom"}, wantQuoted: []bool{false}},
		{name: "words are as written", declaration: "job (a) costs 1.5$", wantWords: []string{"job (a) costs 1.5$"}},
		{name: "a table ends the words", declaration: "the jobs should be {table}", wantWords: []string{"the jobs should be "}, wantBlock: TableBlock},
		{name: "a doc string after a parameter", declaration: `the file "{string}" is staged with {docstring}`, wantWords: []string{"the file ", " is staged with "}, wantTypes: []string{"string"}, wantQuoted: []bool{true}, wantBlock: DocStringBlock},
		{name: "a quoted parameter at both ends", declaration: `"{string}"`, wantWords: []string{"", ""}, wantTypes: []string{"string"}, wantQuoted: []bool{true}},
		{name: "every text type quoted", declaration: `"{url}" "{glob}" "{regexp}" "{[]string}"`, wantWords: []string{"", " ", " ", " ", ""}, wantTypes: []string{"url", "glob", "regexp", "[]string"}, wantQuoted: []bool{true, true, true, true}},
		{name: "adjacent quoted parameters", declaration: `"{string}""{url}"`, wantWords: []string{"", "", ""}, wantTypes: []string{"string", "url"}, wantQuoted: []bool{true, true}},
		{name: "a quote serves one parameter", declaration: `"{string}"{string}"`, wantWords: []string{"", "", `"`}, wantTypes: []string{"string", "string"}, wantQuoted: []bool{true, false}},
		{name: "a custom placeholder quoted", declaration: `deploy to "{environment}"`, wantWords: []string{"deploy to ", ""}, wantTypes: []string{"custom"}, wantQuoted: []bool{true}},
		{name: "a quote on one side stays a word", declaration: `job "{string} ends`, wantWords: []string{`job "`, " ends"}, wantTypes: []string{"string"}, wantQuoted: []bool{false}},
		{name: "quotes away from a parameter stay words", declaration: `say "hi" to {string}`, wantWords: []string{`say "hi" to `, ""}, wantTypes: []string{"string"}, wantQuoted: []bool{false}},
		{name: "a backslash escapes nothing", declaration: `say "{string}\"`, wantWords: []string{`say "`, `\"`}, wantTypes: []string{"string"}, wantQuoted: []bool{false}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Act
			got, err := Parse(tt.declaration)

			// Assert
			require.NoError(t, err)
			assert.Equal(t, tt.declaration, got.Text)
			assert.Equal(t, tt.wantWords, got.Words)
			var types []string
			var quoted []bool
			for _, p := range got.Parameters {
				types = append(types, p.Type)
				quoted = append(quoted, p.Quoted)
			}
			assert.Equal(t, tt.wantTypes, types)
			assert.Equal(t, tt.wantQuoted, quoted)
			assert.Equal(t, tt.wantBlock, got.Block)
		})
	}
}

func TestParseRejectsTheDeclaration(t *testing.T) {
	tests := []struct {
		name        string
		declaration string
		wantErr     string
	}{
		{"unknown placeholder", "job {Name} exists", "unknown placeholder {Name}"},
		{"block not last", "the jobs {table} should be", "{table} must end the declaration"},
		{"empty enum value", "start {enum:AUTO,}", "{enum} has an empty value"},
		{"stray brace", "job } exists", "a brace outside a placeholder"},
		{"unclosed brace", "job {string exists", "a brace outside a placeholder"},
		{"a quoted int", `job "{int}" exists`, "{int} cannot be quoted"},
		{"a quoted duration", `took "{duration}"`, "{duration} cannot be quoted"},
		{"a quoted bool", `dry run "{bool}"`, "{bool} cannot be quoted"},
		{"a quoted status", `status "{status}"`, "{status} cannot be quoted"},
		{"a quoted enum", `start "{enum:AUTO,MANUAL}"`, "{enum:AUTO,MANUAL} cannot be quoted"},
		{"a quoted float", `ratio "{float}"`, "{float} cannot be quoted"},
		{"a quoted size", `at most "{size}"`, "{size} cannot be quoted"},
		{"a quoted list of ints", `ports "{[]int}"`, "{[]int} cannot be quoted"},
		{"a quoted table", `the jobs "{table}"`, "{table} must end the declaration"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Act
			_, err := Parse(tt.declaration)

			// Assert
			require.ErrorIs(t, err, ErrExpression)
			assert.ErrorContains(t, err, tt.wantErr)
		})
	}
}

func TestMustParse(t *testing.T) {
	assert.Equal(t, []string{"the project ", ""}, MustParse(`the project "{string}"`).Words)
	assert.Panics(t, func() { MustParse("job {Name}") })
	assert.Panics(t, func() { MustParse(`job "{int}"`) })
}

// status is a named string with no decoding of its own; phase unmarshals from text.
type (
	status string
	phase  string
)

func (p *phase) UnmarshalText(text []byte) error {
	*p = phase(text)
	return nil
}

func TestExpressionAccepts(t *testing.T) {
	tests := []struct {
		name        string
		declaration string
		params      []reflect.Type
		wantErr     string
	}{
		{name: "the placeholders' own types", declaration: "job {string} took {duration} on {date}", params: []reflect.Type{reflect.TypeFor[string](), reflect.TypeFor[time.Duration](), reflect.TypeFor[step.Date]()}},
		{name: "a kind of the same family", declaration: "merge request {int} is {string}", params: []reflect.Type{reflect.TypeFor[int](), reflect.TypeFor[string]()}},
		{name: "a named type that unmarshals text", declaration: "the status is {status}", params: []reflect.Type{reflect.TypeFor[phase]()}},
		{name: "a named type by its kind alone", declaration: "the status is {status}", params: []reflect.Type{reflect.TypeFor[status]()}, wantErr: "{status} cannot be a expression.status"},
		{name: "any value", declaration: "value {float}", params: []reflect.Type{reflect.TypeFor[any]()}},
		{name: "a list of another int", declaration: "ports {[]int}", params: []reflect.Type{reflect.TypeFor[[]int32]()}},
		{name: "a Glob", declaration: "branch {glob}", params: []reflect.Type{reflect.TypeFor[step.Glob]()}},
		{name: "a regexp", declaration: "log {regexp}", params: []reflect.Type{reflect.TypeFor[*regexp.Regexp]()}},
		{name: "a Table", declaration: "the jobs should be {table}", params: []reflect.Type{typeOfTable}},
		{name: "a DocString", declaration: "staged with {docstring}", params: []reflect.Type{typeOfDocString}},
		{name: "too few", declaration: "job {string} took {duration}", params: []reflect.Type{reflect.TypeFor[string]()}, wantErr: "has 2 values, the function takes 1"},
		{name: "the block is counted", declaration: "the jobs should be {table}", params: nil, wantErr: "has 1 values, the function takes 0"},
		{name: "a duration is not an int64", declaration: "took {duration}", params: []reflect.Type{reflect.TypeFor[int64]()}, wantErr: "{duration} cannot be a int64"},
		{name: "a string is not an int", declaration: "job {string}", params: []reflect.Type{reflect.TypeFor[int]()}, wantErr: "{string} cannot be a int"},
		{name: "a glob is not a string", declaration: "branch {glob}", params: []reflect.Type{reflect.TypeFor[string]()}, wantErr: "{glob} cannot be a string"},
		{name: "a regexp is not a string", declaration: "log {regexp}", params: []reflect.Type{reflect.TypeFor[string]()}, wantErr: "{regexp} cannot be a string"},
		{name: "an enum names its choices", declaration: "start {enum:A,B}", params: []reflect.Type{reflect.TypeFor[int]()}, wantErr: "{enum:A,B} cannot be a int"},
		{name: "a table is not a doc string", declaration: "staged with {docstring}", params: []reflect.Type{typeOfTable}, wantErr: "its block cannot be a step.Table"},
		{name: "a custom placeholder as a string", declaration: "deploy to {environment}", params: []reflect.Type{reflect.TypeFor[string]()}},
		{name: "a custom placeholder as an int", declaration: "scale to {replicas}", params: []reflect.Type{reflect.TypeFor[int]()}},
		{name: "a custom placeholder as a float", declaration: "ratio {ratio}", params: []reflect.Type{reflect.TypeFor[float64]()}},
		{name: "a custom placeholder as a bool", declaration: "dry run {flag}", params: []reflect.Type{reflect.TypeFor[bool]()}},
		{name: "a custom placeholder as a type that unmarshals text", declaration: "phase {phase}", params: []reflect.Type{reflect.TypeFor[phase]()}},
		{name: "a custom placeholder as any value", declaration: "deploy to {environment}", params: []reflect.Type{reflect.TypeFor[any]()}},
		{name: "a custom placeholder is no duration", declaration: "wait {pause}", params: []reflect.Type{reflect.TypeFor[time.Duration]()}, wantErr: "{pause} cannot be a time.Duration"},
		{name: "a custom placeholder is no list", declaration: "deploy to {environment}", params: []reflect.Type{reflect.TypeFor[[]string]()}, wantErr: "{environment} cannot be a []string"},
		{name: "a custom placeholder is no named string by its kind alone", declaration: "the status is {state}", params: []reflect.Type{reflect.TypeFor[status]()}, wantErr: "{state} cannot be a expression.status"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Arrange
			e := MustParse(tt.declaration)

			// Act
			err := e.Accepts(tt.params)

			// Assert
			if tt.wantErr != "" {
				assert.ErrorContains(t, err, tt.wantErr)
				return
			}
			assert.NoError(t, err)
		})
	}
}
