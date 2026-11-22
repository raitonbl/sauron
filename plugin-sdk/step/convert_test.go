package step

import (
	"errors"
	"math"
	"reflect"
	"regexp"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// status is a named string with no decoding of its own.
type status string

// phase is a named string that unmarshals from text.
type phase string

func (p *phase) UnmarshalText(text []byte) error {
	if len(text) == 0 {
		return errors.New("no phase")
	}
	*p = phase(text)
	return nil
}

type port int

func TestAssignable(t *testing.T) {
	tests := []struct {
		name string
		from reflect.Type
		to   reflect.Type
		want bool
	}{
		{name: "the same type", from: typeOfString, to: typeOfString, want: true},
		{name: "int64 to int", from: typeOfInt, to: reflect.TypeFor[int](), want: true},
		{name: "a named int to its basic kind", from: typeOfSize, to: typeOfInt, want: true},
		{name: "an interface it implements", from: typeOfFloat, to: reflect.TypeFor[any](), want: true},
		{name: "a string to a named string", from: typeOfString, to: reflect.TypeFor[status]()},
		{name: "an int to a named int", from: typeOfInt, to: reflect.TypeFor[port]()},
		{name: "a named int to another named int", from: typeOfSize, to: reflect.TypeFor[port]()},
		{name: "a string to a named string that unmarshals text", from: typeOfString, to: reflect.TypeFor[phase](), want: true},
		{name: "a string to a Glob", from: typeOfString, to: reflect.TypeFor[Glob](), want: true},
		{name: "a string to a regexp", from: typeOfString, to: reflect.TypeFor[*regexp.Regexp](), want: true},
		{name: "an int to a type that unmarshals text", from: typeOfInt, to: reflect.TypeFor[phase]()},
		{name: "a duration to an int64", from: typeOfDuration, to: typeOfInt},
		{name: "an int64 to a duration", from: typeOfInt, to: typeOfDuration},
		{name: "a list of another int", from: reflect.TypeFor[[]int64](), to: reflect.TypeFor[[]int](), want: true},
		{name: "a list of strings to a list of globs", from: reflect.TypeFor[[]string](), to: reflect.TypeFor[[]Glob](), want: true},
		{name: "a list of strings to a list of a named string", from: reflect.TypeFor[[]string](), to: reflect.TypeFor[[]status]()},
		{name: "an interface it does not implement", from: typeOfString, to: reflect.TypeFor[error]()},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Act
			got := Assignable(tt.from, tt.to)

			// Assert
			assert.Equal(t, tt.want, got)
		})
	}
}

func TestConvert(t *testing.T) {
	tests := []struct {
		name    string
		value   any
		to      reflect.Type
		want    any
		wantErr string
	}{
		{name: "the same type", value: "x", to: typeOfString, want: "x"},
		{name: "a named string that unmarshals text", value: "SUCCEEDED", to: reflect.TypeFor[phase](), want: phase("SUCCEEDED")},
		{name: "a named string that does not", value: "SUCCEEDED", to: reflect.TypeFor[status](), wantErr: "a string cannot be a step.status"},
		{name: "a string that does not unmarshal", value: "", to: reflect.TypeFor[phase](), wantErr: "no phase"},
		{name: "int64 to int", value: int64(42), to: reflect.TypeFor[int](), want: 42},
		{name: "a size to int64", value: Size(10), to: typeOfInt, want: int64(10)},
		{name: "any", value: 0.5, to: reflect.TypeFor[any](), want: 0.5},
		{name: "a duration", value: time.Minute, to: typeOfDuration, want: time.Minute},
		{name: "a decoded list", value: []any{int64(80), int64(443)}, to: reflect.TypeFor[[]int](), want: []int{80, 443}},
		{name: "an int that does not fit", value: int64(math.MaxInt32 + 1), to: reflect.TypeFor[int32](), wantErr: "does not fit a int32"},
		{name: "a string is not an int", value: "42", to: reflect.TypeFor[int](), wantErr: "a string cannot be a int"},
		{name: "a duration is not an int64", value: time.Minute, to: typeOfInt, wantErr: "a time.Duration cannot be a int64"},
		{name: "a bad list item", value: []any{"x"}, to: reflect.TypeFor[[]int](), wantErr: "item 0: step: a string cannot be a int"},
		{name: "no value", value: nil, to: typeOfString, wantErr: "no value for a string"},
		{name: "a string to a Glob", value: "release/*", to: reflect.TypeFor[Glob](), want: Glob{pattern: "release/*"}},
		{name: "a string to a regexp", value: `ok\s+`, to: reflect.TypeFor[*regexp.Regexp](), want: regexp.MustCompile(`ok\s+`)},
		{name: "a decoded list of globs", value: []any{"a*"}, to: reflect.TypeFor[[]Glob](), want: []Glob{{pattern: "a*"}}},
		{name: "a Glob stays one", value: Glob{pattern: "a*"}, to: reflect.TypeFor[Glob](), want: Glob{pattern: "a*"}},
		{name: "a string that is not a Glob", value: "release/[ab]", to: reflect.TypeFor[Glob](), wantErr: "unsupported glob"},
		{name: "a string that is not a regexp", value: "(", to: reflect.TypeFor[*regexp.Regexp](), wantErr: `"(" is not a *regexp.Regexp`},
		{name: "a string to any stays a string", value: "a*", to: reflect.TypeFor[any](), want: "a*"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Act
			got, err := Convert(tt.value, tt.to)

			// Assert
			if tt.wantErr != "" {
				assert.ErrorContains(t, err, tt.wantErr)
				return
			}
			require.NoError(t, err)
			assert.Equal(t, tt.want, got.Interface())
		})
	}
}
